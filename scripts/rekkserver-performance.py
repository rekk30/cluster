#!/usr/bin/env python3
"""Apply explicitly requested stock-limit performance policy on rekkserver."""
import json
from pathlib import Path
import subprocess
import time
from typing import Any

def nvidia_gpus(root=Path('/sys/bus/pci/devices')):
    return [p for p in root.iterdir()
            if (p / 'vendor').read_text().strip() == '0x10de'
             and (p / 'class').read_text().strip().startswith('0x03')]


def policy_matches(root=Path('/sys')):
    """Read current policy only; missing hardware is drift, query failure is an error."""
    policies = sorted((root / 'devices/system/cpu/cpufreq').glob('policy*'))
    if not policies:
        return False
    try:
        for policy in policies:
            if (policy / 'scaling_governor').read_text().strip() != 'performance':
                return False
            epp = policy / 'energy_performance_preference'
            if epp.exists() and epp.read_text().strip() != 'performance':
                return False
        devices = root / 'bus/pci/devices'
        cards = [p for p in devices.iterdir()
                 if (p / 'vendor').read_text().strip() == '0x1002'
                 and (p / 'class').read_text().strip() in ('0x030000', '0x030200')
                 and (p / 'power_dpm_force_performance_level').exists()]
        if not cards or any((p / 'power/control').read_text().strip() != 'on' or
                            (p / 'power_dpm_force_performance_level').read_text().strip() != 'high' for p in cards):
            return False
        boost = root / 'devices/system/cpu/cpufreq/boost'
        if boost.exists() and boost.read_text().strip() != '1':
            return False
        if nvidia_gpus(devices):
            result = subprocess.run(['nvidia-smi', '--query-gpu=persistence_mode', '--format=csv,noheader'],
                                    capture_output=True, text=True, timeout=10)
            if result.returncode:
                raise RuntimeError('NVIDIA persistence query failed')
            modes = result.stdout.splitlines()
            return bool(modes) and all(mode.strip().lower() == 'enabled' for mode in modes)
        return True
    except OSError:
        return False

def main():
    report: dict[str, Any] = {'cpu': [], 'amd': []}
    for policy in sorted(Path('/sys/devices/system/cpu/cpufreq').glob('policy*')):
        governor = policy / 'scaling_governor'
        available = (policy / 'scaling_available_governors').read_text().split()
        if 'performance' not in available:
            raise RuntimeError('CPU performance governor unavailable')
        governor.write_text('performance')
        epp = policy / 'energy_performance_preference'
        if epp.exists():
            epp.write_text('performance')
        report['cpu'].append({'policy': policy.name, 'governor': governor.read_text().strip(),
                             'epp': epp.read_text().strip() if epp.exists() else None})
    for attempt in range(30):
        cards = [p for p in Path('/sys/bus/pci/devices').iterdir()
                 if (p / 'vendor').read_text().strip() == '0x1002'
                 and (p / 'class').read_text().strip() in ('0x030000', '0x030200')
                 and (p / 'power_dpm_force_performance_level').exists()]
        if cards:
            break
        time.sleep(2)
    else:
        raise RuntimeError('AMD GPU power control unavailable after driver initialization')
    for card in cards:
        runtime_pm = card / 'power/control'
        runtime_pm.write_text('on')
        dpm = card / 'power_dpm_force_performance_level'
        dpm.write_text('high')
        report['amd'].append({'pci': card.name, 'dpm': dpm.read_text().strip(),
                              'runtime_power_control': runtime_pm.read_text().strip()})
    nvidia = nvidia_gpus()
    report['nvidia_present'] = bool(nvidia)
    if nvidia:
        subprocess.run(['nvidia-smi', '-pm', '1'], capture_output=True, text=True, check=True)
    report['nvidia_persistence_enabled'] = bool(nvidia)
    boost = Path('/sys/devices/system/cpu/cpufreq/boost')
    if boost.exists():
        report['cpu_boost_enabled'] = boost.read_text().strip() == '1'
        if not report['cpu_boost_enabled']:
            raise RuntimeError('CPU boost disabled; firmware review required')
    report['stock_power_limits_unchanged'] = True
    destination = Path('/var/lib/ubuntu-migration/performance-applied.json')
    destination.parent.mkdir(parents=True, exist_ok=True)
    destination.write_text(json.dumps(report, indent=2))
    print(json.dumps(report, indent=2))

def self_check():
    import tempfile
    from types import SimpleNamespace
    from unittest.mock import patch
    with tempfile.TemporaryDirectory() as directory:
        root = Path(directory)
        assert nvidia_gpus(root) == []
        for name, vendor, kind in [('amd', '0x1002', '0x030000'), ('audio', '0x10de', '0x040300')]:
            p = root / name
            p.mkdir()
            (p / 'vendor').write_text(vendor)
            (p / 'class').write_text(kind)
        assert nvidia_gpus(root) == []
        p = root / 'nvidia'
        p.mkdir()
        (p / 'vendor').write_text('0x10de')
        (p / 'class').write_text('0x030200')
        assert nvidia_gpus(root) == [p]
        system = root / 'sys'
        cpu = system / 'devices/system/cpu/cpufreq/policy0'
        amd = system / 'bus/pci/devices/amd'
        cpu.mkdir(parents=True)
        (amd / 'power').mkdir(parents=True)
        for path, value in [(cpu / 'scaling_governor', 'performance'),
                            (cpu / 'energy_performance_preference', 'performance'),
                            (amd / 'vendor', '0x1002'), (amd / 'class', '0x030000'),
                            (amd / 'power/control', 'on'),
                            (amd / 'power_dpm_force_performance_level', 'high')]:
            path.write_text(value)
        assert policy_matches(system)
        (cpu / 'scaling_governor').write_text('powersave')
        assert not policy_matches(system)
        (cpu / 'scaling_governor').write_text('performance')
        (amd / 'power_dpm_force_performance_level').write_text('auto')
        assert not policy_matches(system)
        (amd / 'power_dpm_force_performance_level').write_text('high')
        gpu = system / 'bus/pci/devices/nvidia'
        gpu.mkdir()
        (gpu / 'vendor').write_text('0x10de')
        (gpu / 'class').write_text('0x030000')
        for mode, matches in [('Enabled', True), ('Disabled', False), ('', False)]:
            with patch.object(subprocess, 'run', return_value=SimpleNamespace(returncode=0, stdout=mode)):
                assert policy_matches(system) == matches
        with patch.object(subprocess, 'run', return_value=SimpleNamespace(returncode=1, stdout='')):
            try:
                policy_matches(system)
            except RuntimeError:
                pass
            else:
                raise AssertionError('Failed GPU query accepted as compliant')
    print('PASS: GPU discovery and read-only CPU/AMD/NVIDIA policy no-op/drift/error checks')

if __name__ == '__main__':
    import sys
    if sys.argv[1:] == ['--self-check']:
        self_check()
    elif sys.argv[1:] == ['--check']:
        matches = policy_matches()
        print(json.dumps({'compliant': matches}))
        sys.exit(0 if matches else 2)
    elif sys.argv[1:]:
        raise SystemExit('Expected --check, --self-check or no arguments')
    else:
        main()
