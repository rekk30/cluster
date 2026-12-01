# Nomad policy: one secret, one task.
# Used by policy "obsidian-sync". Bound to job obsidian-mcp, group obsidian, task sync.
# Binding in playbooks/roles/cluster_acl/tasks/shared.yml.
# Not user token. Work inside that job only.
# Can: read nomad/jobs/obsidian-vault.
# Cannot: write, delete, other path, other API.
# Note: bound task read nomad/jobs/obsidian-mcp. Job obsidian-vault read
# nomad/jobs/obsidian-vault but no binding here. Check scope before change.

namespace "default" {
  variables {
    # Read: obsidian-vault secret only.
    path "nomad/jobs/obsidian-vault" {
      capabilities = ["read"]
    }
  }
}
