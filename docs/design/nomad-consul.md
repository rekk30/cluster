# Job declaration rules

Template `templates/service.nomad.hcl`: examples only, not deployed, stateless HTTP only. Keep literal job/group/task IDs — ACLs, Variables, dashboards, automation depend on them.

- One authority per concern: inventory = agents/volumes, HCL = jobs, scoped Variables = secrets, explicit copy lists = host files. `file()` embeds at submission, not client runtime.
- Service: bridge + dynamic mapped port, explicit discovery provider, host service/check addresses. App listens container `to` port; Docker `ports` adds mapping.
- True host mode: group + Docker networking agree; app binds allocated/static port. Check Nomad port ledger, not sockets: DNAT can hold a port with no listener.
- Consul catalog only where DNS/catalog consumers need it; Nomad-native discovery where consumers use the API. Keep existing `tinyauth@consulcatalog`.
- Own-job Nomad identity, Consul service identity, Consul task identity stay distinct. Cross-job Variable read needs explicit workload ACL; task KV needs scoped role.
- Digest-pin images; verify amd64/arm64 at that digest and constrain placement. Digest ≠ reproducible source build.
- Static volumes are node-bound; same name on two nodes is not shared data. Search-stack volumes (`metamcp_servers`, `metamcp_cache`, `redis_data`, `rabbitmq_data`) declared per node in `inventory.yaml`; claims are sticky, no replication.
- Singleton writer: count 1, no shared-state canary. `max_parallel=1` is not fencing. Writer absent + drained before destructive state change; migration copies no DB data.
- CPU in MHz; memory reservation drives placement. Bounded `memory_max` allows bursts when oversubscription enabled. `memory_max=-1` (Nomad 1.11.2+) = trusted budget, no hard cap, host OOM risk.
- Reserve OS/native resources + ports. Scheduler headroom ≠ OS free memory; external containers/Strata cgroup count separately.
- Readiness gates traffic; `check_restart` chosen apart for repairable faults. Avoid restart storms on dependency outages. `auto_revert` undoes no migration or external write.
- Group registration uses shutdown delay. Global schema migration is a separate workflow, not every replica prestart.
- No CSI/mesh/Vault/Pack/new orchestrator without measured need. Native TLS stays separate design work.

```sh
just secret-exec just validate templates/service.nomad.hcl
just secret-exec just plan JOB.hcl
```

Validation may call the server; local render ≠ readiness. Review fresh plan + state/capacity before authorized deploy. Never deploy HCL by glob.

Refs: [network](https://developer.hashicorp.com/nomad/docs/job-specification/network), [identity](https://developer.hashicorp.com/nomad/docs/job-specification/identity), [Variables](https://developer.hashicorp.com/nomad/docs/concepts/variables), [stateful](https://developer.hashicorp.com/nomad/docs/concepts/stateful-deployments), [dynamic host volumes](https://developer.hashicorp.com/nomad/docs/stateful-workloads/dynamic-host-volumes).
