#!/usr/bin/env python3
"""Preserve existing images, or explicitly rebuild repository image recipes."""
import argparse
import hashlib
import io
import json
from pathlib import Path
import re
import shlex
import subprocess
import tarfile

REGISTRY = "registry.private.2kb.zip"
RECIPES = {
    "f1": ("rekk@100.100.1.52", "f1-api-fixed:2026", "linux/arm64", "services/f1/Dockerfile"),
    "headless": ("ho", "obsidian-headless:0.0.13-1", "linux/amd64", "services/obsidian-headless/Dockerfile"),
}


def remote(host, *args, **kwargs):
    return subprocess.run(
        ["ssh", "-o", "BatchMode=yes", host, shlex.join(args)], check=True, **kwargs
    )


def inspect(host, image):
    return json.loads(remote(host, "docker", "image", "inspect", image,
                             stdout=subprocess.PIPE).stdout)[0]


def identity(info):
    return info["Id"], info["Os"] + "/" + info["Architecture"], info["RootFS"]


def build_context(root, recipe, base):
    if not re.fullmatch(r"[\w./:-]+@sha256:[0-9a-f]{64}", base):
        raise ValueError("Rebuild requires an immutable --base image@sha256:digest")
    path = root / recipe
    text = path.read_text()
    # Both owned recipes have no COPY/ADD inputs. Do not send the repository/secrets.
    if re.search(r"^\s*(COPY|ADD)\s", text, re.M | re.I):
        raise ValueError("Recipe now needs context inputs; review before publishing")
    text, count = re.subn(r"^FROM [^\n]+", "FROM " + base, text, flags=re.M)
    if count != 1:
        raise ValueError("Expected one FROM instruction")
    output = io.BytesIO()
    with tarfile.open(fileobj=output, mode="w") as archive:
        data = text.encode()
        entry = tarfile.TarInfo("Dockerfile")
        entry.size = len(data)
        archive.addfile(entry, io.BytesIO(data))
    print("recipe-sha256=" + hashlib.sha256(path.read_bytes()).hexdigest(), flush=True)
    return output.getvalue()


def publish(host, publisher, source, destination, platform):
    before = inspect(host, source)
    if identity(before)[1] != platform:
        raise ValueError("Source platform does not match requested platform")
    if host != publisher:
        saver = subprocess.Popen(
            ["ssh", "-o", "BatchMode=yes", host,
             shlex.join(["docker", "save", before["Id"]])], stdout=subprocess.PIPE
        )
        assert saver.stdout is not None
        try:
            remote(publisher, "docker", "load", stdin=saver.stdout)
        finally:
            saver.stdout.close()
            status = saver.wait()
        if status:
            raise RuntimeError("docker save failed")
    loaded = inspect(publisher, before["Id"])
    if identity(before) != identity(loaded):
        raise ValueError("Transferred image identity/layers changed")
    remote(publisher, "docker", "tag", before["Id"], destination)
    remote(publisher, "docker", "push", destination)
    pushed = inspect(publisher, destination)
    repository = destination.rsplit(":", 1)[0]
    pinned = [d for d in pushed.get("RepoDigests", []) if d.startswith(repository + "@")]
    if len(pinned) != 1 or identity(before) != identity(pushed):
        raise ValueError("Missing unambiguous digest or changed image identity")
    print(json.dumps({"image": pinned[0], "config": before["Id"],
                      "platform": platform, "layers": before["RootFS"]["Layers"]}, indent=2))


def self_test():
    import tempfile
    with tempfile.TemporaryDirectory() as directory:
        root = Path(directory)
        (root / "test.Dockerfile").write_text("FROM mutable:latest\nRUN true\n")
        base = "example/base@sha256:" + "a" * 64
        with tarfile.open(fileobj=io.BytesIO(build_context(root, "test.Dockerfile", base))) as archive:
            assert archive.getnames() == ["Dockerfile"]
            file = archive.extractfile("Dockerfile")
            assert file is not None
            assert file.read() == ("FROM " + base + "\nRUN true\n").encode()
        for invalid in ["base:latest", "base@sha256:short", "base;cmd@sha256:" + "a" * 64]:
            try:
                build_context(root, "test.Dockerfile", invalid)
            except ValueError:
                pass
            else:
                raise AssertionError("Mutable/invalid base accepted")
        (root / "test.Dockerfile").write_text("FROM base\nCOPY . /app\n")
        try:
            build_context(root, "test.Dockerfile", base)
        except ValueError:
            pass
        else:
            raise AssertionError("Unexpected context accepted")
    print("self-test passed")


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("recipe", choices=RECIPES, nargs="?")
    parser.add_argument("--publisher", default="ho")
    parser.add_argument("--host", help="Override source/build SSH host")
    parser.add_argument("--source", help="Override existing local image")
    parser.add_argument("--tag", help="New registry tag; required for rebuilds")
    parser.add_argument("--build", action="store_true", help="Explicitly rebuild; never used for preservation")
    parser.add_argument("--base", help="Verified platform-compatible base image@sha256:digest")
    parser.add_argument("--source-root", type=Path, default=Path(__file__).resolve().parents[1])
    parser.add_argument("--self-test", action="store_true")
    args = parser.parse_args()
    if args.self_test:
        self_test()
        return
    if not args.recipe:
        parser.error("recipe required")
    host, source, platform, recipe = RECIPES[args.recipe]
    host, source = args.host or host, args.source or source
    if args.build:
        if not args.base or not args.tag or args.source:
            parser.error("--build requires --base and new --tag; cannot combine with --source")
        if not re.fullmatch(r"[\w][\w.-]{0,127}", args.tag):
            parser.error("Invalid destination tag")
        if args.tag == RECIPES[args.recipe][1].rsplit(":", 1)[-1]:
            parser.error("Rebuild tag must differ from the preserved original tag")
        source = "cluster-rebuild/" + args.recipe + ":" + args.tag
        context = build_context(args.source_root, recipe, args.base)
        native = remote(host, "docker", "version", "--format", "{{.Server.Os}}/{{.Server.Arch}}",
                        stdout=subprocess.PIPE).stdout.decode().strip()
        if native != platform:
            raise ValueError("Build host must have the recipe's native platform")
        remote(host, "docker", "pull", "--platform", platform, args.base)
        if identity(inspect(host, args.base))[1] != platform:
            raise ValueError("Base image platform mismatch")
        remote(host, "docker", "build", "--platform", platform, "--tag", source, "-", input=context)
    repository = "f1-api-fixed" if args.recipe == "f1" else "obsidian-headless"
    tag = args.tag or source.rsplit(":", 1)[-1]
    if not re.fullmatch(r"[\w][\w.-]{0,127}", tag):
        parser.error("Invalid destination tag")
    publish(host, args.publisher, source, f"{REGISTRY}/{repository}:{tag}", platform)


if __name__ == "__main__":
    main()
