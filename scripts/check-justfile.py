"""Check justfile command boundaries without contacting or changing the cluster."""

import json
import os
import re
from pathlib import Path
import shutil
import subprocess
import tempfile


def main():
    root = Path(__file__).resolve().parent.parent
    just = shutil.which("just")
    assert just, "just is required"
    with tempfile.TemporaryDirectory() as directory:
        work = Path(directory)
        shutil.copyfile(root / "justfile", work / "justfile")
        (work / "job.hcl").write_text('job "check" {}\n')
        (work / "nomad").write_text(
            "#!/usr/bin/env python3\n"
            "import json, os, sys\n"
            "with open(os.environ['CALL_LOG'], 'a') as log:\n"
            " log.write(json.dumps([os.environ.get('NOMAD_ADDR'), sys.argv[1:]])+'\\n')\n"
            "sys.exit(int(os.environ.get('PLAN_EXIT', '0')) "
            "if sys.argv[1:3] == ['job', 'plan'] else 0)\n"
        )
        (work / "nomad").chmod(0o700)
        shutil.copyfile(work / "nomad", work / "ansible-playbook")
        (work / "ansible-playbook").chmod(0o700)
        log = work / "calls.jsonl"
        env = dict(os.environ, PATH=f"{work}:{os.environ['PATH']}", CALL_LOG=str(log))
        env.pop("NOMAD_ADDR", None)

        listing = subprocess.run([just, '--list'], cwd=work, env=env, capture_output=True, text=True, check=True).stdout
        visible = set(re.findall(r'^    ([a-z][a-z-]*)', listing, re.M))
        assert visible == {'check', 'status', 'recovery-check', 'config-drift',
                           'config-apply', 'plan', 'deploy'}

        def run(*args, **overrides):
            log.write_text("")
            result = subprocess.run(
                [just, *args], cwd=work, env=dict(env, **overrides),
                capture_output=True, text=True,
            )
            calls = [json.loads(line) for line in log.read_text().splitlines()]
            return result.returncode, calls

        for code in (0, 1):
            rc, calls = run("plan", "job.hcl", PLAN_EXIT=str(code))
            assert rc == 0 and [c[1][1] for c in calls] == ["validate", "plan"]
            assert all(c[0] == "http://100.100.1.52:4646" for c in calls)
        rc, calls = run("deploy", "job.hcl", PLAN_EXIT="255")
        assert rc != 0 and not any(c[1][1] == "run" for c in calls)
        for args in (("deploy", "missing.hcl"),
                     ("validate", "missing.hcl"),
                     ("logs", "id", "name", "invalid")):
            rc, calls = run(*args)
            assert rc != 0 and not calls
        rc, calls = run("deploy", "job.hcl",
                        "inputs with spaces.nomadvars.hcl", PLAN_EXIT="1",
                        NOMAD_ADDR="http://example.invalid:4646")
        assert rc == 0 and [c[1][1] for c in calls] == ["validate", "plan", "run"]
        assert all(c[0] == "http://example.invalid:4646" for c in calls)
        assert all("-var-file=inputs with spaces.nomadvars.hcl" in c[1] for c in calls)
        rc, calls = run("acl-sync", "ho,ampere1")
        assert rc == 0 and len(calls) == 1
        assert calls[0][1] == ["-i", "inventory.yaml", "playbooks/acl.yaml",
                               "-u", "rekk", "--limit", "ho,ampere1"]
        rc, calls = run("acl-sync")
        assert rc == 0 and calls[0][1] == ["-i", "inventory.yaml", "playbooks/acl.yaml", "-u", "rekk"]
        rc, calls = run("config-drift")
        assert rc == 0 and calls[0][1] == ["-i", "inventory.yaml",
                                           "playbooks/check-nomad-config.yaml", "-u", "rekk"]
        rc, calls = run("logs", "id", "name", "stderr")
        assert rc == 0 and calls[0][1] == ["alloc", "logs", "-stderr", "id", "name"]
        tricky = "job $(touch INJECTED); with spaces.hcl"
        (work / tricky).write_text('job "check" {}\n')
        rc, calls = run("plan", tricky)
        assert rc == 0 and all(c[1][-1] == tricky for c in calls)
        assert not (work / "INJECTED").exists()
    print("justfile checks passed; no live cluster calls.")


if __name__ == "__main__":
    main()
