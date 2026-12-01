"""Execute real Ansible task logic against an isolated, non-executing module runner."""
import json
import os
from pathlib import Path
import subprocess
import sys
import tempfile

ROOT = Path(__file__).resolve().parents[1]
SECRET = "SYNTHETIC-PROVISIONING-SECRET-DO-NOT-PRINT"

# The interpreter never executes AnsiballZ modules. Only controller-side Ansible
# conditionals/actions are real; HTTP, package and service operations are simulated.
RUNNER = r'''
import ast,base64,hashlib,json,os,sys
from pathlib import Path
path=Path(sys.argv[1]); tree=ast.parse(path.read_text())
assignment=next((n for n in ast.walk(tree) if isinstance(n,ast.Assign)
                  and any(isinstance(t,ast.Name) and t.id=='ANSIBALLZ_PARAMS' for t in n.targets)),None)
if assignment:
 params=assignment.value
else:
 call=next(n for n in ast.walk(tree) if isinstance(n,ast.Call) and getattr(n.func,'id',None)=='_ansiballz_main')
 params=next(k.value for k in call.keywords if k.arg=='params')
args=json.loads(ast.literal_eval(params))['ANSIBLE_MODULE_ARGS']
name=path.stem.removeprefix('AnsiballZ_')
state_path=Path(os.environ['PROVISION_FIXTURE_STATE']); state=json.loads(state_path.read_text())
state['calls'].append({'module':name,**{k:args[k] for k in ('name','state','method','dest','checksum') if k in args}})
result={'changed':False}
if name=='uri':
 if state.get('fail_api'):
  result={'failed':True,'msg':'synthetic API failure'}
 elif args.get('method')=='GET':
  result.update(status=200,json={'devices':state['devices']})
 else:
  assert args['body']=={'ipv4':'100.100.1.51'}
  assert args['url'].endswith('/device/device-ho/ip')
  state['posts']=state.get('posts',0)+1; result.update(status=204,changed=True)
elif name in ('systemd','systemd_service'):
 unit=args['name']; before=state['units'].get(unit,'inactive'); wanted=args.get('state')
 if wanted:
  after='inactive' if wanted=='stopped' else 'active'; state['units'][unit]=after
  result['changed']=before!=after or wanted=='restarted'
 result['status']={'ActiveState':before,'LoadState':'loaded'}
elif name=='apt':
 result={'failed':True,'msg':'synthetic package failure'} if state.get('fail_apt') else {'changed':False}
elif name=='stat':
 target=args['path']; marker=target.endswith('.cni-plugins-version')
 directory=Path(target).name in ('bin','cache')
 network=target.endswith('network.json')
 stored=state.get('files',{}).get(target,{})
 content=(state.get('installed_id','')+'\n') if marker else state.get('network','') if network else stored.get('content','')
 exists=bool(state.get('installed_id')) if marker else bool(content) if network else bool(stored) if state.get('performance') else Path(target).name not in state.get('missing_plugins',[])
 result['stat']={'exists':exists,'isreg':exists and not directory,'isdir':directory,'executable':exists,
                 'checksum':hashlib.sha1(content.encode()).hexdigest(),'mode':stored.get('mode','0644'),'uid':0,'gid':0}
elif name=='slurp':
 result['content']=base64.b64encode(state['installed_id'].encode()).decode()
elif name=='file':
 result['changed']=False
elif name=='get_url':
 assert args['checksum'].startswith('sha256:https://')
 assert args['checksum'].endswith('.tgz.sha256')
 result['changed']=True
elif name=='unarchive':
 if state.get('fail_extract'): result={'failed':True,'msg':'synthetic extraction failure'}
 else: state['missing_plugins']=[]; result['changed']=True
elif name=='copy':
 destination=args['dest']; content=args.get('content')
 if content is None: content=Path(args['src']).read_text()
 if destination.endswith('.cni-plugins-version'):
  result['changed']=state.get('installed_id')!=content.strip(); state['installed_id']=content.strip()
 elif state.get('performance'):
  value={'content':content,'mode':args.get('mode','0644')}
  result['changed']=state.setdefault('files',{}).get(destination)!=value; state['files'][destination]=value
 else:
  result['changed']=state.get('network')!=content; state['network']=content
elif name=='command' and state.get('performance'):
 command=args.get('_raw_params','')
 if command.endswith('rekkserver-performance.py --check'):
  code=state.get('probe_code',0); result.update(rc=code,stdout='{"compliant":'+('true' if code==0 else 'false')+'}')
 elif command.endswith('docker-gpu-memlock.py'):
  result.update(rc=0,stdout='unchanged')
 elif command.startswith('dockerd --validate'):
  result.update(rc=0,stdout='')
 else: raise RuntimeError('Unexpected command; execution refused')
else:
 raise RuntimeError('Unexpected fixture module; execution refused: '+name)
# ansible-core 2.21 echoes module failure text outside no_log censoring, so the
# simulated API error must not carry the sentinel secret; the registered key does.
state_path.write_text(json.dumps(state)); print(json.dumps(result))
'''


def main():
    with tempfile.TemporaryDirectory(prefix="cluster-provisioning-") as directory:
        temporary = Path(directory)
        interpreter = temporary / "fixture-python"
        interpreter.write_text("#!" + sys.executable + "\n" + RUNNER)
        interpreter.chmod(0o700)
        state_path = temporary / "state.json"
        inventory = temporary / "inventory.json"
        inventory.write_text(json.dumps({"all": {"hosts": {
            name: {"ansible_connection": "local", "ansible_python_interpreter": str(interpreter)}
            for name in ("ho", "localhost", "rekkserver")}}}))
        env = dict(os.environ, PROVISION_FIXTURE_STATE=str(state_path), ANSIBLE_NOCOLOR="1",
                   ANSIBLE_PIPELINING="false", ANSIBLE_RETRY_FILES_ENABLED="false",
                   ANSIBLE_ROLES_PATH=str(ROOT / "playbooks/roles"),
                   ANSIBLE_LOCAL_TEMP=str(temporary / "local"), ANSIBLE_REMOTE_TEMP=str(temporary / "remote"),
                   PYTHONDONTWRITEBYTECODE="1")

        def run(tasks, variables, state, role=None, source_book=None):
            state = dict(state, calls=[], secret=SECRET)
            state_path.write_text(json.dumps(state))
            state_path.chmod(0o600)
            play = {"hosts": "ho", "gather_facts": False, "become": False,
                    "vars": variables, "tasks": tasks}
            if role:
                play["roles"] = [role]
                play["handlers"] = [{"name": "Restart Nomad", "ansible.builtin.systemd_service":
                                     {"name": "nomad", "state": "restarted"}}]
            book = temporary / "play.json"
            book.write_text(json.dumps([play]))
            extra = temporary / "vars.json"
            extra.write_text(json.dumps(dict(variables, ansible_become=False)))
            completed = subprocess.run(["ansible-playbook", "-i", str(inventory), str(source_book or book), "-e", "@" + str(extra)],
                                       capture_output=True, text=True, env=env, timeout=90)
            output = completed.stdout + completed.stderr
            if SECRET in output:
                raise AssertionError("Private fixture diagnostic leaked")
            return completed.returncode, json.loads(state_path.read_text()), output

        device = {"id": "device-ho", "hostname": "ho", "addresses": ["100.100.1.51", "fd00::1"]}
        task = [{"ansible.builtin.include_role": {"name": "set_tailscale_ip"}}]
        variables = {"tailscale_api_key": SECRET, "tailscale_ip": "100.100.1.51"}
        for label, devices, fail, success, posts in [
            ("matching", [device], False, True, 0),
            ("changed", [dict(device, addresses=["100.100.1.50", "fd00::1"])], False, True, 1),
            ("missing", [], False, False, 0),
            ("ambiguous", [device, dict(device, id="other")], False, False, 0),
            ("API failure", [device], True, False, 0),
        ]:
            rc, state, output = run(task, variables, {"devices": devices, "fail_api": fail, "units": {}})
            assert (rc == 0) == success, (label, output[-1800:])
            assert state.get("posts", 0) == posts, label
        for invalid in ("100.100.1.999", "100.100.001.51", "192.168.1.51", "fd00::1"):
            rc, state, _ = run(task, dict(variables, tailscale_ip=invalid), {"devices": [device], "units": {}})
            assert rc != 0 and not state["calls"]

        package_tasks = [{"ansible.builtin.include_tasks": str(ROOT / "playbooks/roles/nomad/tasks/packages.yml")}]
        units = {"apt-daily.timer": "active", "apt-daily-upgrade.timer": "inactive",
                 "apt-daily.service": "inactive", "apt-daily-upgrade.service": "inactive"}
        package_vars = {"nomad_stop_apt_daily_units": True, "nomad_apt_daily_units": list(units),
                        "nomad_version": "2.0.7-1", "consul_version": "2.0.4-1", "nomad_apt_lock_timeout": 1800}
        for failure in (False, True):
            rc, state, output = run(package_tasks, package_vars, {"units": units, "fail_apt": failure})
            assert (rc == 0) != failure, output[-1800:]
            assert state["units"] == units
            resumed = [c["name"] for c in state["calls"] if c.get("state") == "started"]
            assert resumed == ["apt-daily.timer"], resumed
        rc, state, output = run(package_tasks, dict(package_vars, nomad_stop_apt_daily_units=False), {"units": units})
        assert rc == 0 and not any(c["module"].startswith("systemd") for c in state["calls"]), output[-1800:]

        if sys.argv[1:] == ["--foundation-only"]:
            print("PASS: Tailscale matching/change/missing/ambiguous/API failure; APT timer restoration on success/failure/disabled")
            return

        cni_vars = {"ansible_system": "Linux", "ansible_architecture": "x86_64",
                    "cni_dest": str(temporary / "cni/bin"), "cni_config_path": str(temporary / "cni/network.json"),
                    "cni_version_file": str(temporary / "cni/.cni-plugins-version"),
                    "cni_cache_dir": str(temporary / "cni/cache")}
        desired = "linux-amd64-v1.8.0"
        rc, installed, output = run([], cni_vars, {"units": {}, "installed_id": "", "missing_plugins": ["bridge"]}, role="cni")
        assert rc == 0 and installed["installed_id"] == desired, output[-1800:]
        assert any(c["module"] == "get_url" for c in installed["calls"])
        rc, settled, output = run([], cni_vars, installed, role="cni")
        assert rc == 0, output[-1800:]
        assert not any(c["module"] in ("get_url", "unarchive", "systemd_service", "systemd") for c in settled["calls"])
        rc, repaired, output = run([], cni_vars, dict(settled, missing_plugins=["bridge"]), role="cni")
        assert rc == 0 and any(c["module"] == "unarchive" for c in repaired["calls"]), output[-1800:]
        rc, failed, _ = run([], cni_vars, {"units": {}, "installed_id": "old", "fail_extract": True}, role="cni")
        assert rc != 0 and failed["installed_id"] == "old"

        book = ROOT / "playbooks/rekkserver-performance.yaml"
        rc, first, output = run([], {}, {"units": {}, "performance": True}, source_book=book)
        assert rc == 0, output[-1800:]
        rc, matching, output = run([], {}, first, source_book=book)
        assert rc == 0, output[-1800:]
        services = [c for c in matching["calls"] if c["module"] == "systemd_service"]
        assert len(services) == 1 and services[0]["state"] == "started", services
        rc, drift, output = run([], {}, dict(matching, probe_code=2), source_book=book)
        assert rc == 0, output[-1800:]
        assert any(c.get("state") == "restarted" for c in drift["calls"])
        rc, error, _ = run([], {}, dict(matching, probe_code=1), source_book=book)
        assert rc != 0 and not any(c["module"] == "systemd_service" for c in error["calls"])
    print("PASS: real Ansible Tailscale/timer/CNI/performance no-op, drift, failure and isolation checks; modules never executed")


if __name__ == "__main__":
    main()
