set positional-arguments
set dotenv-load := false
set shell := ["bash", "-eu", "-o", "pipefail", "-c"]

export NOMAD_ADDR := env("NOMAD_ADDR", "http://100.100.1.52:4646")

# List available commands.
[private]
default:
    just --list

# Local only: source integrity, syntax, private rendering and isolated checks.
check:
    python3 -B scripts/check-local.py

# Local: install committed git hooks (once per clone; CI is the real gate).
[private]
hooks:
    git config core.hooksPath .githooks

# Local: authenticate and verify the one encrypted dotenv source.
[private]
secrets-check:
    python3 scripts/cluster_secrets.py check

# Live: reconcile scoped Nomad Variables without rotating credentials.
[private]
secrets-sync:
    python3 scripts/cluster_secrets.py sync --apply

# Run one command with secrets decrypted only into process memory.
[private]
secret-exec +command:
    python3 scripts/cluster_secrets.py exec -- "$@"

# Read-only recovery gate; no deployment or restart.
recovery-check:
    python3 scripts/cluster_secrets.py exec -- python3 scripts/check-cluster-recovery.py

# Live: deliver repository-owned host configuration and reload changed consumers.
config-apply:
    python3 scripts/cluster_secrets.py exec -- ansible-playbook -i inventory.yaml playbooks/application-config.yaml -u rekk

# Read-only: list Nomad nodes and jobs.
status:
    nomad node status
    nomad job status

# Read-only: fail if live Nomad host volumes differ from inventory.
config-drift:
    ansible-playbook -i inventory.yaml playbooks/check-nomad-config.yaml -u rekk

# Read-only: inspect one job.
[private]
job-status job:
    nomad job status "$1"

# Read-only: allocation logs; stream is stdout or stderr.
[private]
logs alloc task stream="stdout":
    test "$3" = stdout || test "$3" = stderr
    nomad alloc logs "-$3" "$1" "$2"

# Read-only: validate one job through available Nomad checks; optional variable file.
[private]
validate file var_file="":
    #!/usr/bin/env bash
    set -euo pipefail
    test -f "$1" || { echo 'Job file must exist' >&2; exit 1; }
    args=()
    if [ -n "$2" ]; then args+=("-var-file=$2"); fi
    nomad job validate "${args[@]}" "$1"

# Read-only: validate and plan; allocation changes are a successful plan.
plan file var_file="":
    #!/usr/bin/env bash
    set -euo pipefail
    just validate "$1" "$2"
    args=()
    if [ -n "$2" ]; then args+=("-var-file=$2"); fi
    rc=0
    nomad job plan "${args[@]}" "$1" || rc=$?
    # Nomad returns 1 for a successful plan with allocation changes.
    if [ "$rc" -gt 1 ]; then exit "$rc"; fi

# Changes live cluster: plan, then deploy.
deploy file var_file="":
    #!/usr/bin/env bash
    set -euo pipefail
    just plan "$1" "$2"
    args=()
    if [ -n "$2" ]; then args+=("-var-file=$2"); fi
    nomad job run -detach "${args[@]}" "$1"

# Changes live ACLs/config; optionally limit inventory hosts.
[private]
acl-sync limit="":
    #!/usr/bin/env bash
    set -euo pipefail
    args=()
    if [ -n "$1" ]; then args+=(--limit "$1"); fi
    ansible-playbook -i inventory.yaml playbooks/acl.yaml -u rekk "${args[@]}"
