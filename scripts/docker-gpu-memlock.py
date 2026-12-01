#!/usr/bin/env python3
"""Merge GPU buffer-lock limits while preserving configured Docker runtimes."""
import json
from pathlib import Path
import shutil

path = Path('/etc/docker/daemon.json')
config = json.loads(path.read_text())
wanted = {'Name': 'memlock', 'Soft': -1, 'Hard': -1}
limits = config.setdefault('default-ulimits', {})
if limits.get('memlock') == wanted:
    print('unchanged')
else:
    backup = Path('/var/lib/ubuntu-migration/daemon-before-memlock.json')
    if not backup.exists():
        shutil.copy2(path, backup)
    limits['memlock'] = wanted
    path.write_text(json.dumps(config, indent=2) + '\n')
    print('changed')
