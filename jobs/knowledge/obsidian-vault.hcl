job "obsidian-vault" {
  namespace = "default"
  update {
    max_parallel = 1
    canary       = 0
    auto_revert  = false
  }
  datacenters = ["dc1"]
  type        = "service"

  constraint {
    attribute = "${meta.provider}"
    value     = "hostinger"
  }

  group "vault" {
    count = 1

    volume "vaults" {
      type      = "host"
      source    = "obsidian_vaults"
      read_only = false
    }

    task "obsidian" {
      kill_timeout = "30s"
      driver       = "docker"

      config {
        image      = "registry.private.2kb.zip/obsidian-headless:0.0.13-1@sha256:e251c76cca9a2816c62f7e7cdd9ea2629bc034536cf0ef59dce7a08fb4496231"
        force_pull = false
        entrypoint = ["/bin/sh"]
        args = [
          "-c",
          <<-SCRIPT
            until ob sync-status --path /vaults/Main >/dev/null 2>&1; do
              if [ -z "$OBSIDIAN_EMAIL" ] || [ -z "$OBSIDIAN_PASSWORD" ] || [ -z "$OBSIDIAN_VAULT" ]; then
                echo 'Obsidian Sync needs OBSIDIAN_EMAIL, OBSIDIAN_PASSWORD, and OBSIDIAN_VAULT.'
                sleep 60
                continue
              fi
              if ! ob login --email "$OBSIDIAN_EMAIL" --password "$OBSIDIAN_PASSWORD"; then
                echo 'Obsidian login failed; retrying.'
                sleep 60
                continue
              fi
              if ! ob sync-setup --path /vaults/Main --vault "$OBSIDIAN_VAULT" --device-name ho; then
                echo 'Obsidian Sync setup failed; retrying.'
                sleep 60
              fi
            done
            ob sync-config --path /vaults/Main --mode mirror-remote
            exec ob sync --path /vaults/Main --continuous
          SCRIPT
          ,
        ]
      }

      template {
        destination = "secrets/obsidian.env"
        env         = true
        data        = <<-EOF
OBSIDIAN_EMAIL={{ with nomadVar "nomad/jobs/obsidian-vault" }}{{ .obsidian_email | toJSON }}{{ end }}
OBSIDIAN_PASSWORD={{ with nomadVar "nomad/jobs/obsidian-vault" }}{{ .obsidian_password | toJSON }}{{ end }}
OBSIDIAN_VAULT={{ with nomadVar "nomad/jobs/obsidian-vault" }}{{ .obsidian_vault | toJSON }}{{ end }}
EOF
      }

      volume_mount {
        volume      = "vaults"
        destination = "/vaults"
        read_only   = false
      }

      env {
        XDG_CONFIG_HOME = "/vaults/.obsidian-headless"
      }

      resources {
        cpu        = 50
        memory     = 128
        memory_max = 256
      }

      logs {
        max_files     = 5
        max_file_size = 10
      }
    }

    task "git" {
      kill_timeout = "30s"
      driver       = "docker"

      config {
        image      = "registry.private.2kb.zip/obsidian-headless:0.0.13-1@sha256:e251c76cca9a2816c62f7e7cdd9ea2629bc034536cf0ef59dce7a08fb4496231"
        force_pull = false
        entrypoint = ["/bin/sh"]
        args = [
          "-ec",
          <<-SCRIPT
            cd /vaults/Main
            while true; do
              git add -A
              if ! git diff --cached --quiet; then
                git commit -m "Sync $(date -u '+%Y-%m-%d %H:%M:%S UTC')"
                GIT_SSH_COMMAND='ssh -F /dev/null -i /home/obsidian/.ssh/id_ed25519 -o UserKnownHostsFile=/local/known_hosts -o StrictHostKeyChecking=yes' git push origin main
              fi
              sleep 300
            done
          SCRIPT
          ,
        ]
        volumes = [
          "local/gitconfig:/home/obsidian/.gitconfig:ro",
          "/home/rekk/.ssh:/home/obsidian/.ssh:ro",
        ]
      }

      template {
        destination = "local/gitconfig"
        perms       = "0644"
        data        = file("config/obsidian/gitconfig")
      }

      template {
        destination = "local/known_hosts"
        perms       = "0644"
        data        = file("config/obsidian/known_hosts")
      }

      volume_mount {
        volume      = "vaults"
        destination = "/vaults"
        read_only   = false
      }

      resources {
        cpu        = 50
        memory     = 64
        memory_max = 64
      }

      logs {
        max_files     = 5
        max_file_size = 10
      }
    }
  }
}
