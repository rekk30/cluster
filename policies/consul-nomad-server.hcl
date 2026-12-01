# Consul policy: Nomad server agent.
# Server run control plane. Schedule jobs, track all nodes+services, give identity to jobs.
# Used by per-node token "Nomad agent <hostname>" on server nodes.
# Rendered to /etc/cluster/nomad/acl-consul.hcl, read by Nomad agent.
# Applied by playbooks/roles/cluster_acl/tasks/node.yml.
# Write all nodes+services, ACL, mesh. Read agent info.

# Read: agent info.
agent_prefix "" { policy = "read" }

# Write: all nodes + health.
node_prefix "" { policy = "write" }

# Write: all services + health.
service_prefix "" { policy = "write" }

# Write: create ACL tokens/policies. Needed to give jobs their identity.
acl = "write"

# Write: mesh config + intentions.
mesh = "write"
