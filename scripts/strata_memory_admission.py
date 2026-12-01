"""ExecStartPre admission for the owned M unit; no model starts unless live cgroup limits verify."""
import json
import os
from pathlib import Path
import subprocess
import tempfile

GIB = 1 << 30
MIB = 1 << 20
UNIT = 'strata-gyro-m-abliterated.service'
CGROUP_ROOT = Path('/sys/fs/cgroup')
MEMINFO = Path('/proc/meminfo')
SELF_CGROUP = Path('/proc/self/cgroup')
MANDATORY = ('AnonPages', 'Shmem', 'SUnreclaim', 'KernelStack', 'PageTables', 'Unevictable')


def budget(mem, root, inherited=None):
    for value in [mem[k] for k in ('MemTotal', *MANDATORY)] + [root[k] for k in ('anon', 'kernel', 'shmem')]:
        if type(value) is not int or value < 0:
            raise ValueError('Invalid mandatory-memory measurement')
    reserve = max(sum(mem[k] for k in MANDATORY), sum(root[k] for k in ('anon', 'kernel', 'shmem')))
    ceiling = min(59 * GIB, mem['MemTotal'] - reserve - 2 * GIB)
    if inherited is not None:
        ceiling = min(ceiling, inherited)
    ceiling = int(ceiling) // MIB * MIB
    if ceiling < 45 * GIB:
        raise ValueError('Host-safe model budget below qualified 45 GiB admission floor')
    return {'memory_max_bytes': ceiling, 'memory_high_bytes': 40 * GIB, 'memory_swap_max_bytes': 0,
            'observed_nonmodel_reserve_bytes': reserve, 'safety_bytes': 2 * GIB,
            'inherited_ceiling_bytes': inherited,
            'policy': 'measured mandatory anon/kernel/shmem plus 2 GiB; qualified early reclaim 40 GiB; swap0'}


def pairs(path):
    return {key: int(value) for key, value in (line.split() for line in path.read_text().splitlines())}


def owned_group(text, uid):
    lines = text.splitlines()
    if len(lines) != 1 or not lines[0].startswith('0::/'):
        raise ValueError('Unified cgroup v2 ownership required')
    relative = Path(lines[0][4:])
    if '..' in relative.parts or relative.is_absolute() or relative.name != UNIT or f'user@{uid}.service' not in relative.parts:
        raise ValueError('Admission must execute inside its own user model unit')
    return CGROUP_ROOT / relative


def inherited_ceiling(group):
    own = int((group / 'memory.current').read_text())
    ceilings = []
    for parent in group.parents:
        if parent == CGROUP_ROOT:
            break
        maximum = (parent / 'memory.max').read_text().strip()
        if maximum != 'max':
            # An ancestor also contains other workloads; their current charge is not ours to spend.
            nonmodel = max(0, int((parent / 'memory.current').read_text()) - own)
            ceilings.append(int(maximum) - nonmodel - 2 * GIB)
    return min(ceilings) if ceilings else None


def apply(group, admission):
    expected = {'memory.max': admission['memory_max_bytes'], 'memory.high': admission['memory_high_bytes'], 'memory.swap.max': 0}
    subprocess.run(['systemctl', '--user', 'set-property', '--runtime', UNIT,
                    'MemoryMax=' + str(expected['memory.max']), 'MemoryHigh=' + str(expected['memory.high']), 'MemorySwapMax=0'],
                   check=True, capture_output=True, timeout=15)
    if any((group / name).read_text().strip() != str(value) for name, value in expected.items()):
        raise RuntimeError('Live owned cgroup limits differ from admitted limits')


def main():
    uid = os.getuid()
    if uid != 1000:
        raise ValueError('M admission requires its configured unprivileged owner')
    group = owned_group(SELF_CGROUP.read_text(), uid)
    mem = {}
    for line in MEMINFO.read_text().splitlines():
        key, value = line.split(':', 1)
        if key in ('MemTotal', *MANDATORY):
            fields = value.split()
            if len(fields) != 2 or fields[1] != 'kB':
                raise ValueError('Unknown host memory units')
            mem[key] = int(fields[0]) * 1024
    admission = budget(mem, pairs(CGROUP_ROOT / 'memory.stat'), inherited_ceiling(group))
    apply(group, admission)
    runtime = Path('/run/user') / str(uid)
    temporary = None
    try:
        with tempfile.NamedTemporaryFile(mode='w', dir=runtime, prefix=UNIT + '.admission-', delete=False) as stream:
            temporary = Path(stream.name)
            os.fchmod(stream.fileno(), 0o600)
            json.dump(dict(admission, unit=UNIT), stream, indent=2)
            stream.write('\n')
            stream.flush()
            os.fsync(stream.fileno())
        os.replace(temporary, runtime / (UNIT + '.memory-admission.json'))
    finally:
        if temporary is not None:
            temporary.unlink(missing_ok=True)
    print(json.dumps(dict(admission, unit=UNIT)), flush=True)


if __name__ == '__main__':
    main()
