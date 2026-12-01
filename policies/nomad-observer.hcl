# Nomad policy: watch jobs, no change.
# Used by one token "Cluster observer" (client, global). Two consumers:
#   - Traefik: nomad provider token. Read jobs/allocations, build routes.
#   - Alloy: NOMAD_MONITOR_TOKEN. Scrape /v1/metrics, discover app targets.
# Applied by playbooks/roles/cluster_acl/tasks/shared.yml.
# Can: list jobs, read job, read agent, read node.
# Cannot: submit job, exec alloc, read Variables, write.

namespace "default" {
  capabilities = ["list-jobs", "read-job"]
}

# Read: agent info.
agent { policy = "read" }

# Read: node info.
node { policy = "read" }
