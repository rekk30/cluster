# Consul policy: Nomad client agent.
# Client run jobs on one machine. Must register own node + own services + health.
# Used by per-node token "Nomad agent <hostname>".
# Rendered to /etc/cluster/nomad/acl-consul.hcl, read by Nomad agent.
# Applied by playbooks/roles/cluster_acl/tasks/node.yml.
# Write own node+services. Read agent info. No ACL, no mesh.

# Read: agent info.
agent_prefix "" { policy = "read" }

# Write: own node registration + health.
node_prefix "" { policy = "write" }

# Write: own service registration + health.
service_prefix "" { policy = "write" }
