#!/usr/bin/env python3
"""Candidate-only launcher: full identity and one globally admitted SSD writer.

The coordinator must transition EVERY cache writer before enabling this launcher.
Namespace admission bounds committed/accounted allocation, not transient ext4
allocation or metadata publication; no strict no-transient-overrun claim is made.
"""
import fcntl
import hashlib
import json
import os
from pathlib import Path
import re
import stat
import subprocess
import sys
import tempfile

GIB = 1 << 30
GLOBAL_BUDGET = 400 * GIB
RESERVE = 10 * GIB
UUID = "7de4bbed-9126-4fdb-8ad3-e902717bc51a"
BUDGET_ROOT = Path("/var/lib/cluster/strata-cache/conversations")
OPERATIONAL = {"--prompt-cache", "--prompt-cache-every", "--prompt-cache-root",
               "--conversation-cache-dir", "--conversation-cache-id",
               "--conversation-cache-mib", "--conversation-cache-slots",
               "--conversation-cache-min-free-mib", "--conversation-cache-disk-gib",
               "--conversation-cache-reserve-gib", "--session-min-free-mib"}


def option(args, flag, default=None):
    positions = [i for i, arg in enumerate(args) if arg == flag]
    if len(positions) > 1:
        raise ValueError(f"duplicate option: {flag}")
    if not positions:
        return default
    at = positions[0]
    if at + 1 == len(args) or args[at + 1].startswith("--"):
        raise ValueError(f"missing value: {flag}")
    return args[at + 1]


def replace_option(args, flag, value):
    option(args, flag)
    if flag in args:
        at = args.index(flag)
        del args[at:at + 2]
    args.extend([flag, str(value)])


def no_symlink(path):
    path = Path(os.path.abspath(path))
    for parent in [*reversed(path.parents), path]:
        if parent.is_symlink():
            raise ValueError("cache path must not contain symlinks")
    return path


def verify_uuid(root, expected=UUID):
    mount = json.loads(subprocess.check_output(
        ["findmnt", "--json", "--target", str(root), "--output", "UUID"], text=True))
    if mount["filesystems"][0].get("uuid") != expected:
        raise ValueError("cache SSD absent or wrong UUID; refusing system-disk fallback")


def writer_lock(root):
    fd = os.open(root / ".writer.lock", os.O_RDWR | os.O_CREAT | os.O_CLOEXEC | os.O_NOFOLLOW, 0o600)
    try:
        st = os.fstat(fd)
        if not stat.S_ISREG(st.st_mode) or st.st_uid != os.getuid() or st.st_mode & 0o077:
            raise ValueError("unsafe global writer lock")
        fcntl.flock(fd, fcntl.LOCK_EX | fcntl.LOCK_NB)
        os.set_inheritable(fd, True)  # exec keeps global exclusion for the engine lifetime
        return fd
    except BaseException:
        os.close(fd)
        raise


def physical_footprint(root, own):
    """Charge all root descendants, including directories; never read file data.

    Cross-namespace hardlinks are foreign allocation, never space own eviction
    can reclaim. Unexpected links/mounts/special files and unreadable trees fail.
    """
    root, own = no_symlink(root), no_symlink(own)
    device = root.stat().st_dev
    allocations = {}
    pending = [root]
    while pending:
        path = pending.pop()
        st = path.lstat()
        if st.st_dev != device or not (stat.S_ISREG(st.st_mode) or stat.S_ISDIR(st.st_mode)):
            raise ValueError("cache budget tree contains a link, mount or special file")
        size = st.st_blocks * 512
        if not 0 <= size <= (1 << 64) - 1:
            raise ValueError("invalid physical cache allocation")
        foreign = not path.is_relative_to(own)
        key = (st.st_dev, st.st_ino)
        old = allocations.get(key)
        if old and old[0] != size:
            raise ValueError("cache allocation changed during accounting")
        allocations[key] = (size, foreign or bool(old and old[1]))
        if stat.S_ISDIR(st.st_mode):
            with os.scandir(path) as entries:
                pending.extend(Path(entry.path) for entry in entries)
    total = sum(size for size, _ in allocations.values())
    own_bytes = sum(size for size, foreign in allocations.values() if not foreign)
    if total > (1 << 64) - 1:
        raise ValueError("physical cache accounting overflow")
    return total, own_bytes


def admitted_gib(total, own, available, requested=400):
    if requested < 1 or requested > 400 or own < 0 or total < own:
        raise ValueError("invalid cache budget")
    allowance = min(requested * GIB, GLOBAL_BUDGET - (total - own))
    quota = allowance // GIB
    if total > GLOBAL_BUDGET or quota < 1 or own > quota * GIB or available <= RESERVE:
        raise ValueError("global cache budget/reserve exhausted; refusing startup collection")
    return quota


def sources(args):
    files = set()
    native = option(args, "--native")
    for i, flag in enumerate(args[:-1]):
        value = args[i + 1]
        if flag == "--pack":
            root = Path(value)
            for name in ("index.txt", "dense.bin", "experts.bin", "conversions.json",
                         "native_experts.txt", "experts.bin.src.json", "embd.bin",
                         "extra.bin", "manifest.json", "hadamard.txt"):
                path = root / name
                if path.is_file():
                    files.add(path.resolve())
            tokenizer = root / "tokenizer"
            if not tokenizer.is_dir():
                raise ValueError("pack tokenizer missing")
            files.update(p.resolve() for p in tokenizer.rglob("*") if p.is_file())
            layout = root / "native_experts.txt"
            if layout.exists():
                if not native or not Path(native).is_file():
                    raise ValueError("native expert pack requires explicit resolved --native GGUF")
                for line in layout.read_text().splitlines():
                    if not line.strip() or line.startswith("#"):
                        version = re.match(r"# strata native experts v(\d+)", line)
                        if version and int(version[1]) > 5:
                            raise ValueError("unknown expert layout version")
                        continue
                    columns = line.split()
                    if len(columns) not in (5, 8, 9) or not all(c.isdecimal() for c in columns[:8]):
                        raise ValueError("invalid native expert layout")
                    if len(columns) == 9:
                        roles = columns[8].split(",")
                        if len(roles) not in (1, 3):
                            raise ValueError("invalid native expert shard roles")
                        for name in roles:
                            if name:
                                files.add((Path(native).parent / name).resolve())
        elif flag == "--mtp":
            root = Path(value)
            if not root.is_dir():
                raise ValueError("draft artifact directory missing")
            files.update(p.resolve() for p in root.rglob("*") if p.is_file())
        elif flag in ("--native", "--native-head-gguf", "--native-dense-gguf", "--ple-gguf",
                      "--embd-gguf", "--control-vector", "--control-vector-scaled"):
            if flag == "--control-vector-scaled":
                value = value.rsplit(":", 1)[0]
            path = Path(value)
            if not path.is_file():
                raise ValueError("explicit resolved model artifact missing")
            match = re.fullmatch(r"(.+)-\d{5}-of-(\d{5})\.gguf", path.name)
            if match:
                files.update(path.with_name(f"{match[1]}-{i:05d}-of-{int(match[2]):05d}.gguf").resolve()
                             for i in range(1, int(match[2]) + 1))
            else:
                files.add(path.resolve())
    extra = json.loads(os.environ.get("STRATA_CACHE_EXTRA_ARTIFACTS", "[]"))
    if not isinstance(extra, list) or not all(isinstance(p, str) for p in extra):
        raise ValueError("extra artifacts must be a JSON path array")
    files.update(Path(p).resolve() for p in extra)
    return sorted(files)


def identity(engine, args, database):
    try:
        previous = json.loads(database.read_text())
        if not isinstance(previous, dict):
            previous = {}
    except (OSError, ValueError):
        previous = {}
    files = {Path(engine).resolve(), *sources(args)}
    for root in os.environ.get("LD_LIBRARY_PATH", "").split(os.pathsep):
        if root:
            for pattern in ("libamdhip64.so*", "libhipblas.so*", "libhipblaslt.so*", "librocblas.so*"):
                files.update(p.resolve() for p in Path(root).glob(pattern) if p.is_file())
    records = {}
    for path in sorted(files):
        st = path.stat()
        if not stat.S_ISREG(st.st_mode):
            raise ValueError("artifact is not a regular file")
        stamp = [st.st_dev, st.st_ino, st.st_size, st.st_mtime_ns, st.st_ctime_ns]
        old = previous.get(str(path), {})
        digest = old.get("sha256", "") if isinstance(old, dict) else ""
        if not isinstance(old, dict) or old.get("stamp") != stamp or not re.fullmatch(r"[0-9a-f]{64}", str(digest)):
            sha = hashlib.sha256()
            with path.open("rb") as stream:
                while chunk := stream.read(8 << 20):
                    sha.update(chunk)
            after = path.stat()
            if [after.st_dev, after.st_ino, after.st_size, after.st_mtime_ns, after.st_ctime_ns] != stamp:
                raise ValueError("artifact changed while fingerprinting")
            digest = sha.hexdigest()
        records[str(path)] = {"stamp": stamp, "sha256": digest}
    runtime = []
    i = 0
    while i < len(args):
        if args[i] in OPERATIONAL:
            if i + 1 == len(args):
                raise ValueError("missing cache option value")
            i += 2
        else:
            runtime.append(args[i]); i += 1
    # Secret projections never enter compatibility identity or fingerprint records.
    environment = {k: v for k, v in os.environ.items()
                   if k.startswith("STRATA_") and not k.startswith("STRATA_CACHE_")
                   and not re.search(r"(?:API_KEY|SECRET|PASSWORD|CREDENTIAL|TOKEN|AUTH)", k)}
    backend_env = {k: v for k, v in os.environ.items()
                   if k.startswith(("GGML_", "HIP_", "HIPBLAS", "ROCR_", "ROCBLAS_", "HSA_", "AMD_"))
                   and not re.search(r"(?:API_KEY|SECRET|PASSWORD|CREDENTIAL|TOKEN|AUTH)", k)}
    payload = {"schema": 2, "artifacts": {k: v["sha256"] for k, v in records.items()},
               "args": runtime, "environment": environment, "backend_environment": backend_env}
    database.parent.mkdir(parents=True, exist_ok=True)
    fd, name = tempfile.mkstemp(prefix=".fingerprints-", dir=database.parent)
    try:
        with os.fdopen(fd, "w") as stream:
            json.dump(records, stream, sort_keys=True)
            stream.flush(); os.fsync(stream.fileno())
        os.replace(name, database)
        fd = os.open(database.parent, os.O_RDONLY | os.O_DIRECTORY)
        try:
            os.fsync(fd)
        finally:
            os.close(fd)
    finally:
        if os.path.exists(name):
            os.unlink(name)
    return hashlib.sha256(json.dumps(payload, sort_keys=True, separators=(",", ":")).encode()).hexdigest()[:32]


def main():
    os.umask(0o077)
    args = sys.argv[1:]
    engine = os.environ.get("STRATA_CACHE_ENGINE")
    if not engine:
        raise ValueError("candidate engine must be explicit")
    directory_arg = option(args, "--conversation-cache-dir")
    if directory_arg is None:
        os.execv(engine, [engine, *args])
    if os.environ.get("STRATA_CACHE_WRITERS_TRANSITIONED") != "1":
        raise ValueError("all IQ/M/cache fixture writers must transition to global exclusion first")
    if option(args, "--conversation-cache-id") is not None:
        raise ValueError("cache identity is launcher-owned")
    directory = no_symlink(directory_arg)
    root = no_symlink(BUDGET_ROOT)
    if directory.parent != root or not directory.name.startswith("gyro-m-"):
        raise ValueError("M requires a separate direct-child namespace, never IQ live")
    if not root.is_dir():
        raise ValueError("cache budget root must exist")
    st = root.stat()
    if st.st_uid != os.getuid() or st.st_mode & 0o077:
        raise ValueError("cache budget root must be private and owned")
    verify_uuid(root)
    lock = writer_lock(root)
    try:
        total, own = physical_footprint(root, directory)
        fs = os.statvfs(root)
        requested = int(option(args, "--conversation-cache-disk-gib", "400"))
        if int(option(args, "--conversation-cache-reserve-gib", "10")) != 10:
            raise ValueError("global free-space reserve must remain 10 GiB")
        quota = admitted_gib(total, own, fs.f_bavail * fs.f_frsize, requested)
        # Hash database belongs to M; no IQ fingerprints are rewritten.
        key = identity(engine, args, directory / "model-fingerprints.json")
        replace_option(args, "--conversation-cache-disk-gib", quota)
        replace_option(args, "--conversation-cache-reserve-gib", 10)
        args.extend(["--conversation-cache-id", key])
        # Account tiny fingerprint writes too; do not construct cache if admission changed.
        total, own = physical_footprint(root, directory)
        fs = os.statvfs(root)
        quota = admitted_gib(total, own, fs.f_bavail * fs.f_frsize, quota)
        replace_option(args, "--conversation-cache-disk-gib", quota)
        os.execv(engine, [engine, *args])
    finally:
        os.close(lock)


if __name__ == "__main__":
    try:
        main()
    except Exception as error:
        print(f"Strata candidate cache launcher: {error}", file=sys.stderr)
        sys.exit(1)
