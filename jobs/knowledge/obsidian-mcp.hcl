job "obsidian-mcp" {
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

  group "obsidian" {
    volume "obsidian_mcp_data" {
      type      = "host"
      source    = "obsidian_mcp_data"
      read_only = false
    }
    volume "obsidian_mcp_vault" {
      type      = "host"
      source    = "obsidian_mcp_vault"
      read_only = false
    }
    count = 1

    network {
      mode = "bridge"

      port "mcp" {
        host_network = "tailscale"
        static       = 3102
        to           = 8080
      }
    }

    task "init" {
      logs {
        max_files     = 3
        max_file_size = 5
      }
      resources {
        cpu        = 100
        memory     = 300
        memory_max = 300
      }
      driver = "docker"
      user   = "0"

      volume_mount {
        volume      = "obsidian_mcp_data"
        destination = "/data"
        read_only   = false
      }

      lifecycle {
        hook = "prestart"
      }

      config {
        image   = "busybox:1.37.0@sha256:66a6306db78bf2dbf3487f293aa8d6990d8e506fdffab9cc43fe422becf886e4"
        command = "sh"
        args    = ["-ec", "mkdir -p /data/config /data/vault && chown -R 1001:1001 /data"]
      }
    }

    task "sync" {
      logs {
        max_files     = 3
        max_file_size = 5
      }
      kill_timeout = "30s"
      driver       = "docker"

      volume_mount {
        volume      = "obsidian_mcp_data"
        destination = "/data"
        read_only   = false
      }

      config {
        image      = "registry.private.2kb.zip/obsidian-headless:0.0.13-1@sha256:e251c76cca9a2816c62f7e7cdd9ea2629bc034536cf0ef59dce7a08fb4496231"
        force_pull = false
        entrypoint = ["/bin/sh"]
        args = [
          "-ec",
          <<-SCRIPT
            if ! ob sync-status --path /data/vault >/dev/null 2>&1; then
              ob login --email "$OBSIDIAN_EMAIL" --password "$OBSIDIAN_PASSWORD"
              ob sync-setup --path /data/vault --vault "$OBSIDIAN_VAULT" --device-name obsidian-mcp
            fi
            ob sync-config --path /data/vault --mode bidirectional
            exec ob sync --path /data/vault --continuous
          SCRIPT
          ,
        ]
      }

      template {
        destination = "secrets/obsidian.env"
        env         = true
        data        = <<-EOF
OBSIDIAN_EMAIL={{ with nomadVar "nomad/jobs/obsidian-mcp" }}{{ .obsidian_email | toJSON }}{{ end }}
OBSIDIAN_PASSWORD={{ with nomadVar "nomad/jobs/obsidian-mcp" }}{{ .obsidian_password | toJSON }}{{ end }}
OBSIDIAN_VAULT={{ with nomadVar "nomad/jobs/obsidian-mcp" }}{{ .obsidian_vault | toJSON }}{{ end }}
EOF
      }

      resources {
        cpu        = 50
        memory     = 128
        memory_max = 256
      }
    }

    task "mcp" {
      logs {
        max_files     = 3
        max_file_size = 5
      }
      shutdown_delay = "10s"
      kill_timeout   = "30s"
      driver         = "docker"

      volume_mount {
        volume      = "obsidian_mcp_vault"
        destination = "/vault"
        read_only   = false
      }

      config {
        image      = "registry.private.2kb.zip/obsidian-mcp:go-14@sha256:e2770ba3500015bb37707b797c65cceea97c18b24070ec34f1b2f3404e737249"
        force_pull = true
        ports      = ["mcp"]
        args       = ["-config", "${NOMAD_TASK_DIR}/config.yaml"]
      }

      template {
        destination = "local/config.yaml"
        data        = <<-EOF
server:
  listen: 0.0.0.0:8080
  mcp_path: /mcp
vault:
  path: /vault
postgres:
  url: ""
litellm:
  base_url: http://100.100.1.51:4000
  api_key_env: LITELLM_API_KEY
  rerank_model: jina-reranker-v3.5
search:
  rerank_candidates: 10
EOF
      }

      template {
        destination = "secrets/obsidian-mcp.env"
        env         = true
        data        = <<-EOF
DATABASE_URL={{ with nomadVar "nomad/jobs/obsidian-mcp" }}{{ .database_url | toJSON }}{{ end }}
LITELLM_API_KEY={{ with nomadVar "nomad/jobs/obsidian-mcp" }}{{ .litellm_api_key | toJSON }}{{ end }}
EOF
      }

      resources {
        cpu        = 200
        memory     = 128
        memory_max = 512
      }

      service {
        name     = "obsidian-mcp"
        port     = "mcp"
        provider = "nomad"

        check {
          name     = "obsidian-mcp-ready"
          type     = "http"
          path     = "/readyz"
          interval = "15s"
          timeout  = "10s"
        }
      }
    }

  }
}
