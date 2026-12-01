#!/usr/bin/env python3
"""Read-only recovery smoke checks. No restart/deploy/cold-start implementation."""
import argparse
import hashlib
import ipaddress
import json
import os
from pathlib import Path
import re
import socket
import struct
import subprocess
import sys
import urllib.error
import urllib.parse
import urllib.request


# Identity receipt from the verified 2026-10-04 cluster; changes need review.
NODES = {
    "100.100.1.51": ("Ho", "de6f4c85-a7f8-ee71-ec05-92ad36851f04", "c062cc13-373e-5704-072f-0818a43fbd3c"),
    "100.100.1.52": ("Ampere", "cf48f9d7-ac57-3f60-d665-462540223768", "f4cf8b3f-c3c0-4f71-4638-3dbf2208b0b5"),
    "100.100.2.2": ("rekkserver", "9159bdea-3df5-c609-7ef4-4bec9056cb91", "d68a917d-86c8-8c16-b137-7be2b783ac87"),
    "100.96.114.116": ("macbook16", "7b0bf835-e092-5797-ef4d-02934d762f94", "e3396db0-c1ac-daeb-153e-861de6791bc9"),
}


class CheckError(Exception):
    """Only fixed, non-private diagnostics may reach stdout."""


class NoRedirect(urllib.request.HTTPRedirectHandler):
    def redirect_request(self, req, fp, code, msg, headers, newurl):
        return None


def dns_name(packet, offset):
    labels, seen, end = [], set(), None
    while True:
        if offset in seen or offset >= len(packet):
            raise CheckError("invalid DNS name")
        seen.add(offset)
        size = packet[offset]
        if size & 0xc0 == 0xc0:
            if offset + 1 >= len(packet):
                raise CheckError("invalid DNS pointer")
            if end is None:
                end = offset + 2
            offset = ((size & 0x3f) << 8) | packet[offset + 1]
            continue
        if size & 0xc0 or offset + size + 1 > len(packet):
            raise CheckError("invalid DNS label")
        offset += 1
        if not size:
            return ".".join(labels).lower(), end if end is not None else offset
        labels.append(packet[offset:offset + size].decode("ascii"))
        if sum(len(label) + 1 for label in labels) > 255:
            raise CheckError("DNS name too long")
        offset += size


def dns_answers(packet, transaction, name, qtype):
    if len(packet) < 12:
        raise CheckError("short DNS response")
    ident, flags, questions, answers, _, _ = struct.unpack("!6H", packet[:12])
    if ident != transaction or not flags & 0x8000 or flags & 0x7a00 or questions != 1:
        raise CheckError("DNS ID/flags/question mismatch")
    if flags & 15:
        raise CheckError(f"DNS rcode {flags & 15} (expected NOERROR)")
    question, offset = dns_name(packet, 12)
    if question != name or packet[offset:offset + 4] != struct.pack("!HH", qtype, 1):
        raise CheckError("DNS question mismatch")
    offset += 4
    values = []
    for _ in range(answers):
        owner, offset = dns_name(packet, offset)
        if offset + 10 > len(packet):
            raise CheckError("short DNS record header")
        kind, cls, _, length = struct.unpack("!HHIH", packet[offset:offset + 10])
        offset += 10
        end = offset + length
        if end > len(packet):
            raise CheckError("short DNS record")
        if cls == 1 and kind == qtype and owner == name:
            if kind == 1 and length == 4:
                values.append(socket.inet_ntoa(packet[offset:end]))
            elif kind == 6:
                primary, pos = dns_name(packet, offset)
                mailbox, pos = dns_name(packet, pos)
                if pos + 20 != end or not flags & 0x0400:
                    raise CheckError("invalid or non-authoritative DNS SOA")
                values.append((primary, mailbox, *struct.unpack("!5I", packet[pos:end])))
        offset = end
    if not values:
        raise CheckError("expected DNS answer absent")
    return sorted(values)


def dns_query(server, transport, name, qtype, timeout):
    transaction = int.from_bytes(os.urandom(2), "big")
    question = b"".join(bytes([len(label)]) + label.encode("ascii") for label in name.split(".")) + b"\0"
    packet = struct.pack("!6H", transaction, 0x0100, 1, 0, 0, 0) + question + struct.pack("!HH", qtype, 1)
    try:
        with socket.socket(socket.AF_INET, socket.SOCK_DGRAM if transport == "UDP" else socket.SOCK_STREAM) as sock:
            sock.settimeout(timeout)
            sock.connect((server, 53))
            if transport == "UDP":
                sock.send(packet)
                raw = sock.recv(65535)
            else:
                sock.sendall(struct.pack("!H", len(packet)) + packet)
                def receive(length):
                    raw = b""
                    while len(raw) < length:
                        part = sock.recv(length - len(raw))
                        if not part:
                            raise CheckError("short DNS TCP response")
                        raw += part
                    return raw
                raw = receive(struct.unpack("!H", receive(2))[0])
    except OSError:
        raise CheckError("DNS endpoint unreachable or timed out") from None
    return dns_answers(raw, transaction, name, qtype)


def credential(env, filename):
    value = os.environ.get(env)
    if value:
        return value.strip()
    try:
        from cluster_secrets import environment
        return environment()[env].strip()
    except (OSError, ValueError, KeyError, RuntimeError):
        raise CheckError("admin credential unavailable") from None


def decode_json(raw):
    try:
        return json.loads(raw)
    except (ValueError, UnicodeError):
        raise CheckError("invalid JSON response") from None


def rpc_result(raw):
    # Streamable MCP may return JSON or SSE. Never echo server errors/content.
    if raw.lstrip().startswith(b"{"):
        value = decode_json(raw)
    else:
        values = [decode_json(line[5:].strip()) for line in raw.splitlines() if line.startswith(b"data:")]
        values = [v for v in values if isinstance(v, dict) and v.get("id") == 1]
        if len(values) != 1:
            raise CheckError("invalid MCP event response")
        value = values[0]
    if not isinstance(value, dict) or value.get("id") != 1 or "error" in value or "result" not in value:
        raise CheckError("MCP request failed")
    return value["result"]


class Checker:
    def __init__(self, timeout):
        self.timeout = timeout
        self.failed = 0
        self.opener = urllib.request.build_opener(urllib.request.ProxyHandler({}), NoRedirect())
        self.nomad = os.environ.get("NOMAD_ADDR", "http://100.100.1.52:4646").rstrip("/")
        self.consul = os.environ.get("CONSUL_HTTP_ADDR", "http://100.100.1.52:8500").rstrip("/")
        self.nt = credential("NOMAD_TOKEN", "nomad-admin.token")
        self.ct = credential("CONSUL_HTTP_TOKEN", "consul-admin.token")
        self.nodes = {}
        self.soa = None

    def http(self, url, headers=None, data=None, blob=False, method=None):
        parsed = urllib.parse.urlsplit(url)
        if parsed.scheme not in ("http", "https") or not parsed.hostname or parsed.username or parsed.password:
            raise CheckError("unsafe endpoint URL")
        req = urllib.request.Request(url, headers=headers or {}, data=data, method=method)
        try:
            response = self.opener.open(req, timeout=self.timeout)
        except urllib.error.HTTPError as exc:
            # Registry redirects to object storage. Credentials never follow it.
            if blob and exc.code in (301, 302, 303, 307, 308) and exc.headers.get("Location"):
                return self.http(urllib.parse.urljoin(url, exc.headers["Location"]), method=method)
            raise CheckError(f"HTTP {exc.code}") from None
        except (OSError, ValueError):
            raise CheckError("endpoint unreachable") from None
        with response:
            raw = response.read(8 * 1024 * 1024 + 1)
            if len(raw) > 8 * 1024 * 1024:
                raise CheckError("response exceeds smoke-check limit")
            return raw, response.headers

    def api(self, product, path):
        base, header, token = (self.nomad, "X-Nomad-Token", self.nt) if product == "nomad" else (self.consul, "X-Consul-Token", self.ct)
        return decode_json(self.http(base + path, {header: token})[0])

    def check(self, label, fn):
        try:
            detail = fn()
            print(f"PASS {label}" + (f": {detail}" if detail else ""))
        except CheckError as exc:
            self.failed += 1
            print(f"FAIL {label}: {exc}")
        except Exception:
            self.failed += 1
            print(f"FAIL {label}: unexpected response or local error (private details suppressed)")

    def leaders(self, product, port):
        leader = self.api(product, "/v1/status/leader")
        peers = self.api(product, "/v1/status/peers")
        if leader != f"100.100.1.52:{port}" or peers != [leader]:
            raise CheckError("leadership differs from sole Ampere server receipt")
        return "Ampere sole leader/peer"

    def identities(self, product):
        rows = self.api(product, "/v1/nodes" if product == "nomad" else "/v1/catalog/nodes")
        indexed = {r["Address"]: r for r in rows}
        if product == "nomad":
            self.nodes = {r["ID"]: r for r in rows}
        for address, (name, nid, cid) in NODES.items():
            row = indexed.get(address)
            if not row or row["ID"] != (nid if product == "nomad" else cid):
                raise CheckError(f"{name} missing or identity changed")
            if product == "nomad" and (row["Status"] != "ready" or row.get("Drain")):
                raise CheckError(f"{name} not ready or draining")
        if set(indexed) != set(NODES):
            raise CheckError("unexpected cluster nodes; review identity receipt")
        return "four original identities" + (", ready" if product == "nomad" else "")

    def jobs(self):
        jobs = self.api("nomad", "/v1/jobs")
        bad = []
        for job in jobs:
            if job.get("Stop") or job.get("Type") not in ("service", "system"):
                continue
            spec = self.api("nomad", "/v1/job/" + urllib.parse.quote(job["ID"], safe=""))
            summary = job["JobSummary"]["Summary"]
            for group in spec["TaskGroups"]:
                state = summary.get(group["Name"], {})
                wanted = len(NODES) if spec["Type"] == "system" and job["ID"] == "alloy-system" else group["Count"]
                if state.get("Running", 0) < wanted or state.get("Starting", 0) or state.get("Queued", 0):
                    bad.append(job["ID"])
        if bad:
            raise CheckError("workload counts not converged: " + ", ".join(sorted(set(bad))))
        return f"{len(jobs)} jobs inspected; configured groups converged"

    def consul_health(self):
        rows = self.api("consul", "/v1/health/state/any")
        if not rows or any(r["Status"] != "passing" for r in rows):
            raise CheckError("missing checks or non-passing Consul health")
        return f"{len(rows)} checks passing"

    def endpoints(self, name):
        rows = self.api("nomad", "/v1/service/" + urllib.parse.quote(name, safe="")) or []
        if rows:
            return [f"http://{r['Address']}:{r['Port']}" for r in rows]
        rows = self.api("consul", "/v1/health/service/" + urllib.parse.quote(name, safe=""))
        if not rows or any(c["Status"] != "passing" for r in rows for c in r["Checks"]):
            raise CheckError("service absent or unhealthy")
        return [f"http://{r['Service']['Address'] or r['Node']['Address']}:{r['Service']['Port']}" for r in rows]

    def ready(self, name, path):
        for base in self.endpoints(name):
            raw, _ = self.http(base + path)
            if name == "grafana" and decode_json(raw).get("database") != "ok":
                raise CheckError("Grafana database unhealthy")
        return "all discovered endpoints responded"

    def dns(self, server, transport, name, qtype, expected=None):
        values = dns_query(server, transport, name, qtype, self.timeout)
        if expected is not None and values != expected:
            raise CheckError("DNS answer differs from identity receipt")
        if qtype == 1 and expected is None and not all(ipaddress.ip_address(value).is_global for value in values):
            raise CheckError("public DNS answer contains non-public address")
        if qtype == 6:
            if self.soa is not None and self.soa != values:
                raise CheckError("private DNS SOA differs between servers/transports")
            self.soa = values
        return "NOERROR; " + ("authoritative SOA agrees" if qtype == 6 else "expected A answer" if expected else "public A answer present")

    def registry(self):
        spec = self.api("nomad", "/v1/job/obsidian-mcp")
        image = next(t["Config"]["image"] for g in spec["TaskGroups"] for t in g["Tasks"] if t["Name"] == "mcp")
        match = re.fullmatch(r"[^/]+/(.+?)(?::[^/@]+)?@(sha256:[0-9a-f]{64})", image)
        if not match:
            raise CheckError("MCP image lacks registry digest")
        repo, digest = match.groups()
        base = self.endpoints("registry")[0]
        auth = {"Authorization": os.environ["REGISTRY_AUTHORIZATION"]} if os.environ.get("REGISTRY_AUTHORIZATION") else {}
        self.http(base + "/v2/", auth)
        headers = {"Accept": "application/vnd.oci.image.manifest.v1+json, application/vnd.docker.distribution.manifest.v2+json, application/vnd.oci.image.index.v1+json, application/vnd.docker.distribution.manifest.list.v2+json"}
        headers.update(auth)
        def manifest(digest):
            if not re.fullmatch(r"sha256:[0-9a-f]{64}", digest):
                raise CheckError("invalid manifest digest")
            raw, _ = self.http(base + "/v2/" + repo + "/manifests/" + digest, headers)
            if "sha256:" + hashlib.sha256(raw).hexdigest() != digest:
                raise CheckError("registry manifest digest mismatch")
            return decode_json(raw)
        root = manifest(digest)
        # Current MCP placement is Ho-only (provider + persistent host volumes).
        # Fail closed on placement changes; review required platforms with receipt.
        if not any(c.get("LTarget") == "${meta.provider}" and c.get("RTarget") == "hostinger"
                   and c.get("Operand") == "=" for c in spec.get("Constraints", [])):
            raise CheckError("MCP placement changed; review required registry platforms")
        for arch in ("amd64",):
            selected = root
            if "manifests" in root:
                children = [m for m in root["manifests"] if m.get("platform", {}).get("os") == "linux"
                            and m["platform"].get("architecture") == arch
                            and m["platform"].get("variant", "") in ("", "v8")]
                if len(children) != 1:
                    raise CheckError("required registry platform missing or ambiguous")
                selected = manifest(children[0]["digest"])
            descriptors = [selected["config"], *selected["layers"]]
            for descriptor in descriptors:
                if not re.fullmatch(r"sha256:[0-9a-f]{64}", descriptor["digest"]):
                    raise CheckError("invalid blob digest")
                _, response_headers = self.http(base + "/v2/" + repo + "/blobs/" + descriptor["digest"], auth, blob=True, method="HEAD")
                if int(response_headers.get("Content-Length", -1)) != descriptor["size"]:
                    raise CheckError("registry blob HEAD size mismatch")
            config = selected["config"]["digest"]
            blob, _ = self.http(base + "/v2/" + repo + "/blobs/" + config, auth, blob=True)
            if "sha256:" + hashlib.sha256(blob).hexdigest() != config:
                raise CheckError("registry config digest mismatch")
            config_json = decode_json(blob)
            if config_json.get("os") != "linux" or config_json.get("architecture") != arch:
                raise CheckError("registry config platform mismatch")
        return "Ho MCP linux/amd64 manifest/config digests verified; config/layer HEAD sizes verified; no complete cold pull"

    def remote(self, job, task, action):
        allocations = self.api("nomad", "/v1/job/" + job + "/allocations")
        allocations = [a for a in allocations if a["ClientStatus"] == "running" and a["DesiredStatus"] == "run" and a.get("TaskStates", {}).get(task, {}).get("State") == "running"]
        if len(allocations) != 1:
            raise CheckError("expected exactly one running task")
        alloc = allocations[0]
        address = self.nodes.get(alloc["NodeID"], {}).get("Address")
        if address not in NODES:
            raise CheckError("task node not in verified identity receipt")
        payload = REMOTE.replace("__PARAMS__", repr((alloc["ID"], task, action)))
        try:
            result = subprocess.run(["ssh", "-o", "BatchMode=yes", "-o", "StrictHostKeyChecking=yes", "-o", "UpdateHostKeys=no", "-o", "ConnectTimeout=8", os.environ.get("CLUSTER_CHECK_SSH_USER", "root") + "@" + address, "python3 -"], input=payload.encode(), stdout=subprocess.PIPE, stderr=subprocess.DEVNULL, timeout=max(45, self.timeout * 3))
        except (OSError, subprocess.TimeoutExpired):
            raise CheckError("read-only SSH probe unavailable or timed out") from None
        if result.returncode:
            raise CheckError("read-only SSH/container probe failed (private output suppressed)")
        value = decode_json(result.stdout)
        if not value.get("ok"):
            raise CheckError("read-only container/state probe failed (private output suppressed)")
        return value["detail"]

    def mcp(self):
        base = self.endpoints("obsidian-mcp")[0]
        self.http(base + "/readyz")
        headers = {"Content-Type": "application/json", "Accept": "application/json, text/event-stream"}
        if os.environ.get("OBSIDIAN_MCP_TOKEN"):
            headers["Authorization"] = "Bearer " + os.environ["OBSIDIAN_MCP_TOKEN"]
        request = {"jsonrpc": "2.0", "id": 1, "method": "initialize", "params": {"protocolVersion": "2024-11-05", "capabilities": {}, "clientInfo": {"name": "cluster-recovery-read-only", "version": "1"}}}
        raw, response_headers = self.http(base + "/mcp", headers, json.dumps(request).encode())
        initialized = rpc_result(raw)
        headers["MCP-Protocol-Version"] = initialized["protocolVersion"]
        if response_headers.get("Mcp-Session-Id"):
            headers["Mcp-Session-Id"] = response_headers["Mcp-Session-Id"]
        self.http(base + "/mcp", headers, b'{"jsonrpc":"2.0","method":"notifications/initialized"}')
        raw, _ = self.http(base + "/mcp", headers, b'{"jsonrpc":"2.0","id":1,"method":"tools/list","params":{}}')
        tools = rpc_result(raw)["tools"]
        if not {"note_read", "vault_search"}.issubset({t["name"] for t in tools}):
            raise CheckError("expected read-only vault tools absent")
        return f"ready + MCP initialized; {len(tools)} tools discovered; no notes touched"

    def monitoring(self):
        # Actual Alloy labels are host/cadvisor/nomad/alloy, not node.
        selector = 'up{job=~"host|cadvisor|nomad|alloy"}'
        query = f'{selector} == 1 and (time() - timestamp({selector}) < 120)'
        base = self.endpoints("mimir")[0]
        data = decode_json(self.http(base + "/prometheus/api/v1/query?" + urllib.parse.urlencode({"query": query}))[0])
        rows = data.get("data", {}).get("result", [])
        expected = {(job, node["Name"]) for node in self.nodes.values() for job in ("host", "cadvisor", "nomad", "alloy")}
        found = {(r["metric"].get("job"), r["metric"].get("node")) for r in rows}
        if data.get("status") != "success" or len(expected) != 16 or found != expected or len(rows) != 16:
            raise CheckError("four-node host/container/agent/Alloy scrapes missing, stale, or down")
        other = decode_json(self.http(base + "/prometheus/api/v1/query?" + urllib.parse.urlencode({"query": "up == 0"}))[0])
        down = other.get("data", {}).get("result", [])
        if down:
            print(f"WARN monitoring: {len(down)} other scrape targets down; inspect Mimir privately")
        return "16 core scrape series up across four original nodes, samples younger than 120s"


# Remote helper emits only fixed diagnostics/counts, never command stdout/errors.
REMOTE = r'''
import hashlib,json,os,pathlib,subprocess
alloc,task,action = __PARAMS__
def run(args):
    p=subprocess.run(args,stdout=subprocess.PIPE,stderr=subprocess.DEVNULL,timeout=25)
    if p.returncode: raise RuntimeError()
    return p.stdout
try:
    candidates=run(['docker','ps','-q','--filter','label=com.hashicorp.nomad.alloc_id='+alloc]).decode().split()
    ids=[cid for cid in candidates if run(['docker','inspect','--format','{{.Name}}',cid]).decode().strip()=='/'+task+'-'+alloc]
    if len(ids)!=1: raise RuntimeError()
    container=ids[0]
    def execute(args): return run(['docker','exec',container]+args)
    if action=='postgres':
        result=execute(['sh','-ec','export PGPASSWORD="$POSTGRES_PASSWORD"; export PGOPTIONS="-c default_transaction_read_only=on -c statement_timeout=5000"; exec psql -X -qAt -U "$POSTGRES_USER" -d postgres -c "SELECT 1, current_setting(\'transaction_read_only\'), pg_is_in_recovery();"'])
        if result.strip()!=b'1|on|f': raise RuntimeError()
        detail='SELECT 1; read-only transaction; primary recovered'
    elif action=='rabbitmq':
        execute(['rabbitmq-diagnostics','-q','check_running'])
        execute(['rabbitmq-diagnostics','-q','check_local_alarms'])
        state=json.loads(execute(['rabbitmqctl','cluster_status','--formatter','json']))
        if state['running_nodes']!=['rabbit@790e7e8d639c']: raise RuntimeError()
        queues=json.loads(execute(['rabbitmqctl','list_queues','name','durable','messages','--formatter','json']))
        detail='original rabbit@790e7e8d639c running; no alarms; queues='+str(len(queues))+' durable='+str(sum(bool(q['durable']) for q in queues))+' messages='+str(sum(int(q['messages']) for q in queues))
    elif action=='sync-mirror':
        status=execute(['ob','sync-status','--path','/vaults/Main'])
        if b'mirror-remote' not in status: raise RuntimeError()
        detail='mirror sync configuration present; mode mirror-remote; task running'
    elif action=='sync-mcp':
        status=execute(['ob','sync-status','--path','/data/vault'])
        if b'bidirectional' not in status: raise RuntimeError()
        def tree(root):
            rows=[]
            for p in pathlib.Path(root).rglob('*.md'):
                if '.git' in p.parts: continue
                rows.append((str(p.relative_to(root)),hashlib.sha256(p.read_bytes()).hexdigest()))
            return sorted(rows)
        mirror=tree('/srv/cluster/obsidian/vaults/Main'); mcp=tree('/var/lib/cluster/obsidian-mcp/vault')
        if not mirror or mirror!=mcp: raise RuntimeError()
        detail='MCP bidirectional sync configured; task running; '+str(len(mirror))+' Markdown paths/content hashes match mirror'
    elif action=='git':
        script="""cd /vaults/Main
export GIT_OPTIONAL_LOCKS=0
export GIT_SSH_COMMAND='ssh -F /dev/null -i /home/obsidian/.ssh/id_ed25519 -o UserKnownHostsFile=/home/obsidian/.ssh/known_hosts -o StrictHostKeyChecking=yes -o UpdateHostKeys=no -o BatchMode=yes -o ConnectTimeout=8'
test "$(git remote get-url origin)" = git@github.com:rekk30/obsidian.git || exit 1
test "$(git symbolic-ref --short HEAD)" = main || exit 1
test -z "$(git status --porcelain)" || exit 1
local_head=$(git rev-parse HEAD) || exit 1
remote_head=$(git ls-remote --exit-code origin refs/heads/main) || exit 1
test "$local_head" = "${remote_head%%[[:space:]]*}" || exit 1
"""
        execute(['sh','-ec',script])
        detail='expected origin/main reachable; clean worktree; local HEAD equals remote main (no fetch/push)'
    else: raise RuntimeError()
    print(json.dumps({'ok':True,'detail':detail}))
except Exception:
    print(json.dumps({'ok':False}))
'''


def self_check():
    assert rpc_result(b'{"jsonrpc":"2.0","id":1,"result":{"tools":[]}}') == {"tools": []}
    assert rpc_result(b'event: message\ndata: {"id":1,"result":{"ok":true}}\n\n') == {"ok": True}
    for private in [b'{"id":1,"error":{"message":"PRIVATE_TOKEN"}}', b'PRIVATE_TOKEN', b'data: {"id":2,"result":{}}']:
        try:
            rpc_result(private)
        except CheckError as exc:
            assert "PRIVATE_TOKEN" not in str(exc)
        else:
            raise AssertionError("bad/private response accepted")
    name = "private.2kb.zip"
    wire = b"\x07private\x032kb\x03zip\0"
    question = wire + struct.pack("!HH", 6, 1)
    soa = b"\x02ns\xc0\x0c\x0ahostmaster\xc0\x0c" + struct.pack("!5I", 2026100401, 3600, 600, 86400, 30)
    packet = struct.pack("!6H", 42, 0x8500, 1, 1, 0, 0) + question + b"\xc0\x0c" + struct.pack("!HHIH", 6, 1, 30, len(soa)) + soa
    expected = [("ns.private.2kb.zip", "hostmaster.private.2kb.zip", 2026100401, 3600, 600, 86400, 30)]
    assert dns_answers(packet, 42, name, 6) == expected
    for flags in (0x8502, 0x8700, 0x8100, 0x0500):
        bad = packet[:2] + struct.pack("!H", flags) + packet[4:]
        try:
            dns_answers(bad, 42, name, 6)
        except CheckError:
            pass
        else:
            raise AssertionError("DNS error/truncated/non-authoritative response accepted")
    try:
        dns_name(b"\xc0\0", 0)
    except CheckError:
        pass
    else:
        raise AssertionError("DNS pointer loop accepted")
    a_question = wire + struct.pack("!HH", 1, 1)
    a_packet = struct.pack("!6H", 42, 0x8100, 1, 1, 0, 0) + a_question + b"\xc0\x0c" + struct.pack("!HHIH", 1, 1, 30, 4) + socket.inet_aton("100.100.1.51")
    assert dns_answers(a_packet, 42, name, 1) == ["100.100.1.51"]
    from unittest.mock import patch
    probe = Checker.__new__(Checker)
    probe.timeout, probe.soa = 1, None
    with patch.dict(globals(), dns_query=lambda *args: ["100.100.1.51"]):
        assert probe.dns("server", "UDP", "ns.private.2kb.zip", 1, ["100.100.1.51"])
        for query, expected_a in [("example.com", None), ("nomad.service.consul", ["100.100.1.52"])]:
            try:
                probe.dns("server", "TCP", query, 1, expected_a)
            except CheckError:
                pass
            else:
                raise AssertionError("wrong private/public DNS answer accepted")

    # ARM-first index must select Ho's amd64 child; all layers require HEAD.
    objects, heads = {}, []
    def store(value):
        raw = json.dumps(value).encode()
        digest = "sha256:" + hashlib.sha256(raw).hexdigest()
        objects[digest] = raw
        return {"digest": digest, "size": len(raw)}
    config = store({"os": "linux", "architecture": "amd64"})
    layer = store({"test": "layer"})
    child = store({"config": config, "layers": [layer]})
    index = store({"manifests": [{"platform": {"os": "linux", "architecture": "arm64"}, "digest": "sha256:" + "0" * 64},
                                 {"platform": {"os": "linux", "architecture": "amd64"}, **child}]})
    checker = Checker.__new__(Checker)
    checker.api = lambda product, path: {"Constraints": [{"LTarget": "${meta.provider}", "RTarget": "hostinger", "Operand": "="}],
                                "TaskGroups": [{"Tasks": [{"Name": "mcp", "Config": {"image": "registry/test@" + index["digest"]}}]}]}
    checker.endpoints = lambda name: ["http://registry"]
    def http(url, headers=None, data=None, blob=False, method=None):
        if url.endswith("/v2/"):
            return b"", {}
        digest = url.rsplit("/", 1)[1]
        if method == "HEAD":
            heads.append(digest)
            if digest not in objects:
                raise CheckError("HTTP 404")
            return b"", {"Content-Length": str(len(objects[digest]))}
        return objects[digest], {}
    checker.http = http
    assert "linux/amd64" in checker.registry()
    assert heads == [config["digest"], layer["digest"]]
    del objects[layer["digest"]]
    try:
        checker.registry()
    except CheckError:
        pass
    else:
        raise AssertionError("missing registry layer accepted")
    compile(REMOTE.replace("__PARAMS__", repr(("alloc", "task", "git"))), "remote-helper", "exec")
    print("PASS self-check: sanitized JSON/SSE errors; DNS compressed SOA/A and failure gates; platform selection and missing-layer HEAD gate")


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--self-check", action="store_true", help="offline parser/error-handling check")
    parser.add_argument("--timeout", type=int, default=12, help="per-HTTP-request timeout seconds")
    args = parser.parse_args()
    if args.self_check:
        self_check()
        return 0
    if not 1 <= args.timeout <= 120:
        parser.error("--timeout must be 1..120")
    try:
        c = Checker(args.timeout)
    except CheckError as exc:
        print(f"FAIL setup: {exc}")
        return 1
    for product, port in [("nomad", 4647), ("consul", 8300)]:
        c.check(product + " leadership", lambda p=product, n=port: c.leaders(p, n))
        c.check(product + " identities", lambda p=product: c.identities(p))
    c.check("workload readiness", c.jobs)
    c.check("Consul health", c.consul_health)
    for server in ("100.100.1.51", "100.100.1.52"):
        for transport in ("UDP", "TCP"):
            for name, qtype, expected in [("private.2kb.zip", 6, None),
                                          ("ns.private.2kb.zip", 1, ["100.100.1.51"]),
                                          ("nomad.service.consul", 1, ["100.100.1.52"]),
                                          ("example.com", 1, None)]:
                c.check(f"DNS {server} {transport} {name}", lambda s=server, t=transport, n=name, q=qtype, e=expected: c.dns(s, t, n, q, e))
    for name, path in [("registry", "/v2/"), ("obsidian-mcp", "/readyz"), ("rabbitmq-metrics", "/metrics"), ("grafana", "/api/health"), ("loki", "/ready"), ("mimir", "/ready"), ("alloy", "/-/ready")]:
        c.check(name + " readiness", lambda n=name, p=path: c.ready(n, p))
    c.check("registry platform metadata/config + layer availability", c.registry)
    for job, task, action in [("postgres", "postgres", "postgres"), ("rabbitmq", "rabbitmq", "rabbitmq"), ("obsidian-vault", "obsidian", "sync-mirror"), ("obsidian-mcp", "sync", "sync-mcp"), ("obsidian-vault", "git", "git")]:
        c.check(action, lambda j=job, t=task, a=action: c.remote(j, t, a))
    c.check("Obsidian MCP protocol", c.mcp)
    c.check("monitoring ingestion", c.monitoring)
    print(f"SUMMARY {c.failed} failed checks; read-only smoke run; no cold start performed")
    return int(bool(c.failed))


if __name__ == "__main__":
    sys.exit(main())
