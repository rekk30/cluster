#!/usr/bin/env python3
"""One encrypted dotenv source; scoped runtime delivery and in-memory execution."""
import argparse
import json
import os
from pathlib import Path
import re
import shlex
import stat
import subprocess
import sys
import tempfile
import urllib.error
import urllib.request

ROOT = Path(__file__).resolve().parents[1]
SECRET_FILE = ROOT / 'secrets/cluster.env'
BINDINGS_FILE = ROOT / 'secrets/bindings.json'


class SecretError(RuntimeError):
    pass


def parse_env(text):
    result = {}
    for line in text.splitlines():
        if not line.strip() or line.lstrip().startswith('#'):
            continue
        key, sep, value = line.partition('=')
        if not sep or not re.fullmatch(r'[A-Z][A-Z0-9_]*', key) or key in result:
            raise SecretError('Invalid or duplicate dotenv field')
        try:
            result[key] = json.loads(value) if value.startswith('"') else value
        except ValueError:
            raise SecretError('Invalid quoted dotenv field') from None
        if not isinstance(result[key], str) or '\0' in result[key]:
            raise SecretError('Invalid dotenv value')
    return result


def load():
    env = dict(os.environ)
    env.setdefault('SOPS_AGE_KEY_FILE', str(Path.home()/'.config/sops/age/age.key'))
    r = subprocess.run(['sops', '--decrypt', '--input-type', 'dotenv', '--output-type', 'dotenv', str(SECRET_FILE)],
                       env=env, capture_output=True, text=True)
    if r.returncode:
        raise SecretError('SOPS decryption failed; check age identity and encrypted source')
    return parse_env(r.stdout)


def bindings():
    return json.loads(BINDINGS_FILE.read_text())


def check(values):
    manifest = bindings()
    keys = set(manifest.get('environment', {}).values())
    keys.update(manifest.get('docker_auth', {}).values())
    for section in ('nomad_variables', 'submission_inputs', 'host_files'):
        keys.update(k for fields in manifest.get(section, {}).values() for k in fields.values())
    if not keys <= values.keys():
        raise SecretError('Missing central secret bindings')
    print('Encrypted source verified:', len(values), 'fields; all bindings present.')


def save(values):
    """Encrypt entirely in memory; atomic replacement contains ciphertext only."""
    identity=Path.home()/'.config/sops/age/age.key'
    r=subprocess.run(['age-keygen','-y',str(identity)],capture_output=True,text=True)
    if r.returncode:raise SecretError('Age identity unavailable')
    plain=''.join(k+'='+json.dumps(v,ensure_ascii=True)+'\n' for k,v in sorted(values.items()))
    r=subprocess.run(['sops','--encrypt','--filename-override',str(SECRET_FILE),
                      '--input-type','dotenv','--output-type','dotenv','--age',r.stdout.strip(),'/dev/stdin'],
                     input=plain,capture_output=True,text=True,cwd=ROOT)
    if r.returncode:raise SecretError('Encryption failed')
    fd,path=tempfile.mkstemp(prefix='.cluster-env-',dir=SECRET_FILE.parent)
    try:
        with os.fdopen(fd,'w') as out:out.write(r.stdout);out.flush();os.fsync(out.fileno())
        os.replace(path,SECRET_FILE)
    finally:
        if os.path.exists(path):os.unlink(path)
    if load()!=values:raise SecretError('Encrypted source verification failed')


def environment(values=None):
    values = load() if values is None else values
    env = dict(os.environ)
    env.update(values)
    for alias, key in bindings().get('environment', {}).items():
        if key not in values:
            raise SecretError('Missing environment binding')
        env[alias] = values[key]
    for fields in bindings().get('submission_inputs', {}).values():
        for variable,key in fields.items():
            env['NOMAD_VAR_'+variable]=values[key]
    return env


class NoRedirect(urllib.request.HTTPRedirectHandler):
    def redirect_request(self, req, fp, code, msg, headers, newurl):
        return None


def sync(values, apply=False):
    manifest = bindings()
    token = values[manifest['environment']['NOMAD_TOKEN']]
    base = os.environ.get('NOMAD_ADDR', 'http://100.100.1.52:4646').rstrip('/')
    opener = urllib.request.build_opener(urllib.request.ProxyHandler({}), NoRedirect())
    def request(path, body=None):
        headers = {'X-Nomad-Token': token}
        if body is not None:
            headers['Content-Type'] = 'application/json'
        req = urllib.request.Request(base+path, data=None if body is None else json.dumps(body).encode(), headers=headers,
                                     method='GET' if body is None else 'PUT')
        try:
            with opener.open(req, timeout=30) as response:
                return json.load(response)
        except urllib.error.HTTPError as exc:
            if exc.code == 404 and body is None:
                return {'Items': {}, 'ModifyIndex': 0}
            raise SecretError('Nomad variable operation rejected; no values disclosed') from None
    for path, fields in manifest.get('nomad_variables', {}).items():
        if any(key not in values for key in fields.values()):
            raise SecretError('Missing Nomad Variable binding')
        desired = {item: values[key] for item,key in fields.items()}
        current = request('/v1/var/'+path)
        if all(current.get('Items', {}).get(k)==v for k,v in desired.items()):
            print(path, 'unchanged')
            continue
        if apply:
            request('/v1/var/'+path+'?cas='+str(current['ModifyIndex']),
                    {'Items': dict(current.get('Items', {}), **desired)})
        print(path, 'synchronized' if apply else 'would synchronize')


def self_check():
    assert parse_env('ONE="quote\\\" and \\n newline"\nTWO=plain=tail')['ONE']=='quote" and \n newline'
    assert parse_env('TWO=plain=tail')['TWO']=='plain=tail'
    for text in ['A="x"\nA="y"', 'bad-key=x', 'A="unterminated', 'A="\\u0000"']:
        try:parse_env(text)
        except SecretError:pass
        else:raise AssertionError('Malformed dotenv accepted')
    import contextlib
    import io
    from unittest.mock import patch
    manifest = {'environment': {'NOMAD_TOKEN': 'TEST_TOKEN'},
                'nomad_variables': {'nomad/jobs/check': {'key': 'TEST_KEY'}},
                'submission_inputs': {'check': {'image': 'TEST_IMAGE'}}}
    values = {'TEST_TOKEN': 'synthetic-token', 'TEST_KEY': 'synthetic-key', 'TEST_IMAGE': 'example/image'}
    writes = []
    class Opener:
        def open(self, request, timeout):
            if request.data:
                assert request.full_url.endswith('?cas=9')
                writes.append(json.loads(request.data))
            return io.StringIO(json.dumps({'Items': {'existing': 'keep'}, 'ModifyIndex': 9}))
    with patch(__name__ + '.bindings', return_value=manifest), \
         patch.object(urllib.request, 'build_opener', return_value=Opener()), \
         contextlib.redirect_stdout(io.StringIO()):
        env = environment(values)
        assert env['NOMAD_TOKEN'] == 'synthetic-token' and env['NOMAD_VAR_image'] == 'example/image'
        sync(values)
        assert not writes
        sync(values, apply=True)
    assert writes == [{'Items': {'existing': 'keep', 'key': 'synthetic-key'}}]
    print('Secret parser, scoped aliases and CAS merge self-check passed; no credentials loaded.')


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('action', choices=['check','sync','exec','shell-env','self-check'])
    parser.add_argument('--apply', action='store_true')
    parser.add_argument('command', nargs=argparse.REMAINDER)
    args=parser.parse_args()
    if args.action=='self-check':
        self_check();return
    values=load()
    if args.action=='check':
        check(values)
    elif args.action=='sync':
        # argparse REMAINDER retains --apply after the action.
        sync(values,args.apply or args.command==['--apply'])
    elif args.action=='exec':
        command=args.command[1:] if args.command[:1]==['--'] else args.command
        if not command:raise SecretError('Command required')
        os.execvpe(command[0],command,environment(values))
    else:
        if not stat.S_ISFIFO(os.fstat(sys.stdout.fileno()).st_mode):
            raise SecretError('Shell bootstrap must use a private process-substitution pipe')
        for alias,key in bindings().get('environment', {}).items():
            print('export '+alias+'='+shlex.quote(values[key]))


if __name__=='__main__':
    try:main()
    except (SecretError,OSError,KeyError,ValueError):
        print('Secret operation failed; private values suppressed.',file=sys.stderr)
        sys.exit(1)
