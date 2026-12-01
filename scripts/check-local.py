"""Credential-free local source/render/syntax/test gate. Never deploys or probes hosts."""
import ast
import contextlib
import importlib.util
import io
import json
import os
from pathlib import Path
import re
import shlex
import shutil
import subprocess
import sys
import tarfile
import urllib.parse
from unittest.mock import patch

sys.dont_write_bytecode = True
ROOT = Path(__file__).resolve().parents[1]
MARIMO = Path(os.environ.get('MARIMO_DIR', str(Path.home() / 'projects/marimo-cluster'))).expanduser()


class CheckError(Exception):
    pass


def require(condition, message):
    if not condition:
        raise CheckError(message)


def run(label, command, timeout=180):
    result = subprocess.run(command, cwd=ROOT, capture_output=True, text=True, timeout=timeout)
    if result.returncode:
        # Child diagnostics may echo source text; never publish raw render/error bodies.
        raise CheckError(label + ' failed (exit ' + str(result.returncode) + '); rerun named local check privately')
    print('PASS:', label)
    return result.stdout


def main():
    os.chdir(ROOT)
    allowed = {'PATH', 'HOME', 'TMPDIR', 'TMP', 'TEMP', 'SYSTEMROOT', 'LANG', 'LC_ALL', 'TERM', 'SSL_CERT_FILE', 'SSL_CERT_DIR'}
    environment = {key: value for key, value in os.environ.items() if key in allowed}
    environment.update(PYTHONDONTWRITEBYTECODE='1', ANSIBLE_NOCOLOR='1', ANSIBLE_RETRY_FILES_ENABLED='false')
    os.environ.clear()
    os.environ.update(environment)
    for tool in ('ansible', 'ansible-playbook', 'ansible-galaxy', 'go', 'nomad', 'rg', 'just'):
        require(shutil.which(tool), 'Required local tool missing: ' + tool)

    try:
        import yaml
    except ModuleNotFoundError:
        # Reuse Ansible's already-installed YAML dependency; no new package/install.
        result = subprocess.run(['ansible', '--version'], capture_output=True, text=True)
        match = re.search(r'(?m)^\s*python version = .*\(([^()]+)\)\s*$', result.stdout)
        require(match and Path(match[1]).is_file() and Path(match[1]).resolve() != Path(sys.executable).resolve(),
                'Cannot locate Ansible Python/YAML environment')
        assert match is not None
        os.execv(match[1], [match[1], '-B', str(Path(__file__).resolve())])

    visible = subprocess.check_output(['rg', '--files', '--hidden', '--no-require-git'], text=True).splitlines()
    require('secrets/cluster.env' in visible, 'Encrypted secret authority is ignored')
    require(not any(p.startswith(('trash/', '.opencode/', '.pi/')) for p in visible), 'Private/archive state visible to source selection')
    suspect = re.compile(r'-----BEGIN (?:RSA |EC |OPENSSH )?PRIVATE KEY-----|gh[pousr]_[A-Za-z0-9]{20,}|(?<![A-Za-z0-9])sk-[A-Za-z0-9_-]{20,}')
    for name in visible:
        path = ROOT / name
        require(path.stat().st_size <= 5 * 1024 * 1024, 'Unexpected large source artifact: ' + name)
        try:
            text = path.read_text()
        except UnicodeDecodeError:
            continue
        if path.suffix == '.py':
            try:
                ast.parse(text, filename=name)
            except SyntaxError:
                raise CheckError('Python syntax: ' + name) from None
        require(not suspect.search(text), 'Credential/private-key indicator requires review: ' + name)
    print('PASS: source selection, artifact sizes, Python syntax and credential indicators')

    requirements = yaml.safe_load((ROOT / 'playbooks/requirements.yml').read_text())['roles']
    installed_output = subprocess.run(['ansible-galaxy', 'role', 'list'], capture_output=True, text=True)
    require(installed_output.returncode == 0, 'Cannot inspect installed Ansible roles')
    installed = dict(re.findall(r'(?m)^- ([^,]+), (\S+)\s*$', installed_output.stdout))
    for role in requirements:
        require(installed.get(role['name']) == role['version'], 'Install pinned role requirements: ' + role['name'])
    print('PASS: installed Ansible roles match requirements.yml')
    for path in sorted((ROOT / 'playbooks').glob('*.yaml')):
        run('syntax ' + str(path.relative_to(ROOT)), ['ansible-playbook', '-i', 'inventory.yaml', '--syntax-check', str(path)])

    jobs, rendered, inputs = {}, {}, set()
    for path in sorted((ROOT / 'jobs').glob('*/*.hcl')):
        text = path.read_text()
        match = re.search(r'^job\s+"([^"]+)"', text, re.M)
        require(match and match[1] not in jobs, 'Missing/duplicate job ID: ' + str(path.relative_to(ROOT)))
        assert match is not None
        name = match[1]
        jobs[name] = str(path.relative_to(ROOT))
        for source in re.findall(r'file\("([^"]+)"\)', text):
            require((ROOT / source).is_file(), 'Missing HCL source input: ' + source)
            inputs.add(source)
        result = subprocess.run(['nomad', 'job', 'run', '-output', str(path)], capture_output=True, text=True)
        require(result.returncode == 0, 'Local job rendering: ' + jobs[name])
        rendered[name] = json.loads(result.stdout)  # Never saved or printed.
    index = dict(re.findall(r'\| ([^|]+) \| `([^`]+\.hcl)` \|', (ROOT / 'docs/jobs.md').read_text()))
    require(jobs == index and bool(jobs), 'docs/jobs.md does not match active definitions')
    print('PASS:', len(jobs), 'local job renders/index entries;', len(inputs), 'source inputs')

    bindings = json.loads((ROOT / 'secrets/bindings.json').read_text())
    encrypted = {}
    for line in (ROOT / 'secrets/cluster.env').read_text().splitlines():
        key, separator, value = line.partition('=')
        if separator and re.fullmatch(r'[A-Z][A-Z0-9_]*', key):
            require(value.startswith('ENC[AES256_GCM,'), 'Plaintext central secret field detected')
            encrypted[key] = True
    references = set(bindings.get('environment', {}).values()) | set(bindings.get('docker_auth', {}).values())
    for section in ('nomad_variables', 'submission_inputs', 'host_files'):
        for target, fields in bindings.get(section, {}).items():
            references.update(fields.values())
            if section == 'nomad_variables' and target.startswith('nomad/jobs/'):
                require(target.removeprefix('nomad/jobs/') in jobs, 'Retired job remains in delivery bindings: ' + target)
            if section == 'submission_inputs':
                require(target in jobs, 'Retired submission inputs: ' + target)
    require(references <= encrypted.keys(), 'Binding references missing encrypted fields')
    for payload in rendered.values():
        for group in payload['Job']['TaskGroups']:
            for task in group['Tasks']:
                for template in task.get('Templates') or []:
                    for target in re.findall(r'nomadVar\s+"([^"]+)"', template.get('EmbeddedTmpl') or ''):
                        require(target in bindings['nomad_variables'], 'Template Variable has no source binding: ' + target)
    print('PASS: encrypted-only authority, active delivery mappings and rendered Variable references')

    inventory = yaml.safe_load((ROOT / 'inventory.yaml').read_text())
    hosts = inventory['raspberry']['hosts']
    routing = yaml.safe_load((ROOT / 'config/traefik/dynamic/traefik-dynamic.yaml').read_text())['http']
    for service, role, port in [('nomad-service', 'nomad_roles', 4646), ('consul-service', 'consul_roles', 8500)]:
        expected = {f"http://{host['tailscale_ip']}:{port}" for host in hosts.values() if 'server' in host.get(role, [])}
        actual = {item['url'] for item in routing['services'][service]['loadBalancer']['servers']}
        require(expected and actual == expected, 'Management routing mismatches declared server roles: ' + service)
    for router in ('nomad', 'consul'):
        require(routing['routers'][router]['middlewares'][0] == 'control-plane-admins', 'Management allowlist ordering changed')

    application = yaml.safe_load((ROOT / 'playbooks/application-config.yaml').read_text())
    edge = next(play for play in application if play.get('name') == 'Deliver repository-owned shared edge configuration')
    delivered = set(edge['vars']['glance_files'])
    sources = [ROOT / 'config/dashboard/dynacat.yml'] + [ROOT / 'config/dashboard' / name for name in delivered if name.endswith('.css')]
    css = {f'assets/{name}' for source in sources for name in re.findall(r'/assets/([\w.-]*\.css)', source.read_text())}
    require(css and css <= delivered and 'assets/services.js' in delivered,
            'Dashboard CSS/JS import omitted from delivery')
    require(all((ROOT / 'config/dashboard' / name).is_file() for name in delivered), 'Missing dashboard delivery input')
    reachable = set()
    def visit(path):
        path = path.resolve()
        if path in reachable:
            return
        require(path.is_file(), 'Missing dashboard include')
        reachable.add(path)
        for name in re.findall(r'\$include:\s*([^\n]+)', path.read_text()):
            visit(path.parent / name.strip())
    visit(ROOT / 'config/dashboard/dynacat.yml')
    require(all(str(path.relative_to(ROOT / 'config/dashboard')) in delivered for path in reachable), 'Dashboard include omitted from copy list')
    for task in edge['tasks']:
        if task.get('name') == 'Deliver complete Traefik routing sources':
            require(all((ROOT / item['src']).is_file() for item in task['loop']), 'Missing routing source')
    print('PASS: management topology/allowlists and dashboard/routing delivery closure')

    dockerfiles = [ROOT / name for name in visible if name.startswith('services/') and 'Dockerfile' in Path(name).name]
    for path in sorted(dockerfiles):
        text = path.read_text()
        stages = set()
        for line in text.splitlines():
            if not line.startswith('FROM '):
                continue
            parts = shlex.split(line)
            source = parts[1]
            if source.startswith('${'):
                variable = source[2:-1]
                default = re.search(r'^ARG ' + re.escape(variable) + r'=(\S+)', text, re.M)
                require(default is not None, 'Build argument has no pinned default: ' + str(path.relative_to(ROOT)))
                assert default is not None
                source = default[1]
            require(re.search(r'@sha256:[0-9a-f]{64}$', source) or source in stages,
                    'Mutable unguarded image base: ' + str(path.relative_to(ROOT)))
            if len(parts) >= 4 and parts[2].upper() == 'AS':
                stages.add(parts[3])
        for line in text.splitlines():
            if not line.startswith('COPY ') or '--from=' in line:
                continue
            operands = line.removeprefix('COPY ').strip()
            parts = json.loads(operands) if operands.startswith('[') else shlex.split(operands)
            require(all((path.parent / name).exists() for name in parts[:-1]), 'Missing Docker COPY source: ' + str(path.relative_to(ROOT)))
    spec = importlib.util.spec_from_file_location('image_publisher', ROOT / 'scripts/publish-local-images.py')
    assert spec is not None and spec.loader is not None
    publisher = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(publisher)
    with contextlib.redirect_stdout(io.StringIO()):
        for recipe in publisher.RECIPES.values():
            source = (ROOT / recipe[3]).read_text().splitlines()[0].split()[1]
            with tarfile.open(fileobj=io.BytesIO(publisher.build_context(ROOT, recipe[3], source))) as archive:
                require(archive.getnames() == ['Dockerfile'], 'Unexpected standalone image context')

    if not MARIMO.exists():
        print('SKIP: Marimo app source not present at', MARIMO)
    else:
        spec = importlib.util.spec_from_file_location('marimo_ops', MARIMO / 'ops.py')
        assert spec is not None and spec.loader is not None
        operations = importlib.util.module_from_spec(spec)
        spec.loader.exec_module(operations)
        calls = []
        def fake_remote(host, args, **kwargs):
            calls.append(args)
            if args[:2] == ['docker', 'build']:
                with tarfile.open(fileobj=io.BytesIO(kwargs['input']), mode='r:gz') as archive:
                    names = set(archive.getnames())
                    require({'hub.Dockerfile', 'receiver.Dockerfile', 'kernel.Dockerfile', 'docker-wrapper.py',
                             'publish/core.py', 'publish/start.py'} <= names, 'Incomplete Marimo build context')
                    require(not any(name.startswith('secrets/') for name in names), 'Private input in build context')
            return subprocess.CompletedProcess(args, 0, stdout=json.dumps({'digest': 'sha256:' + '0' * 64}).encode())
        with patch.object(operations, 'remote', side_effect=fake_remote), contextlib.redirect_stdout(io.StringIO()):
            operations.build()
            full = list(calls)
            calls.clear()
            operations.build('example/hub@sha256:' + 'a' * 64, kernels=False)
            require(not any('--target' in args for args in calls), 'Addon build unexpectedly rebuilds kernels')
            require(any('--build-arg' in args for args in calls), 'Pinned Hub base override lost')
            try:
                operations.build('mutable:latest')
            except ValueError:
                pass
            else:
                raise CheckError('Mutable Hub base accepted')
        require(sum(args[:2] == ['docker', 'build'] for args in full) == 4, 'Full build misses a platform image')
        require(not any(args[:2] == ['docker', 'tag'] or
                        (args[:2] == ['docker', 'push'] and '/marimo-gpu:' in args[3]) for args in full),
                'Existing GPU cache would be overwritten/uploaded')
        require(all(':build-' in args[args.index('--tag') + 1] for args in full if args[:2] == ['docker', 'build']),
                'Build tags reuse deployed cache aliases')
    for path in sorted((ROOT / 'docs').rglob('*.md')):
        for target in re.findall(r'\]\(([^)]+)\)', path.read_text()):
            target = target.split('#', 1)[0]
            if target and not urllib.parse.urlsplit(target).scheme:
                require((path.parent / target).exists(), 'Broken local doc link: ' + str(path.relative_to(ROOT)))
    print('PASS: immutable/guarded image bases, complete build contexts and doc links')

    python = sys.executable
    checks = [
        ('command guards', [python, '-B', 'scripts/check-justfile.py']),
        ('provisioning fixtures', [python, '-B', 'scripts/check-provisioning.py']),
        ('secret parser', [python, '-B', 'scripts/cluster_secrets.py', 'self-check']),
        ('performance policy', [python, '-B', 'scripts/rekkserver-performance.py', '--self-check']),
        ('recovery protocol', [python, '-B', 'scripts/check-cluster-recovery.py', '--self-check']),
        ('image publisher', [python, '-B', 'scripts/publish-local-images.py', '--self-test']),
        ('Strata observer', [python, '-B', 'scripts/strata-observer.py', '--self-check']),
        ('search vet', ['go', '-C', 'services/search/mcp', 'vet', './...']),
        ('search tests', ['go', '-C', 'services/search/mcp', 'test', './...']),
    ]
    if MARIMO.exists():
        checks += [
            ('kernel admission', [python, '-B', str(MARIMO / 'docker-wrapper.py'), '--self-check']),
            ('owned notebook fixtures', [python, '-B', str(MARIMO / 'checks/check-fixtures.py')]),
            ('notebook image check', [python, '-B', str(MARIMO / 'checks/test-image.py')]),
        ]
    else:
        print('SKIP: Marimo app source not present at', MARIMO)
    for label, command in checks:
        run(label, command)
    print('Local gate passed; no decryption, host access, live health checks, deployment or dependency installation.')


if __name__ == '__main__':
    try:
        main()
    except CheckError as error:
        print('FAIL:', error, file=sys.stderr)
        sys.exit(1)
    except Exception as error:
        print('FAIL: local gate error (' + type(error).__name__ + '); private/source diagnostics suppressed', file=sys.stderr)
        sys.exit(1)
