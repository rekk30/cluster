# Consul policy: read catalog only.
# Consul hold list of nodes, services, ports, tags, health. No metrics, no app data.
# Used by one token "Cluster catalog reader". Three consumers:
#   - Consul DNS: agent dns token. Answer *.service.consul lookups.
#   - Traefik: consulCatalog token. Read services+health, build routes.
#   - Alloy: CONSUL_MONITOR_TOKEN. Find services tag "metrics", scrape them.
# Applied by playbooks/roles/cluster_acl/tasks/shared.yml.
# Read only. No write, no KV, no ACL change.

# Read: nodes + health.
node_prefix "" { policy = "read" }

# Read: services + health.
service_prefix "" { policy = "read" }

# Read: agent info.
agent_prefix "" { policy = "read" }
