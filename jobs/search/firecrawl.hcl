job "firecrawl" {
  namespace = "default"
  update {
    max_parallel = 1
    canary       = 0
    auto_revert  = true
  }
  datacenters = ["dc1"]
  type        = "service"

  group "server" {
    count = 1

    constraint {
      attribute = "${meta.provider}"
      operator  = "="
      value     = "oracle"
    }

    network {
      mode = "bridge"
      port "http" {
        host_network = "tailscale"
        to           = 3002
      }
    }

    task "server" {
      # No shutdown_delay: Nomad wedged in the delay when the task had already
      # exited, leaving the allocation pending for days.
      kill_timeout = "30s"
      driver         = "docker"

      resources {
        cpu        = 1000
        memory     = 4096
        memory_max = 16384
      }

      config {
        image      = "ghcr.io/firecrawl/firecrawl:latest@sha256:c7313cc1dc1e3e8d8de93044904c62189c48d3ceffee46d3e69d351ddf79aab9"
        force_pull = true
        ports      = ["http"]
      }

      template {
        destination = "secrets/app.env"
        env         = true
        change_mode = "restart"
        perms       = "0600"
        data        = <<-EOF
{{ with nomadVar "nomad/jobs/firecrawl" }}
BULL_AUTH_KEY={{ .bull_auth_key | toJSON }}
NUQ_DATABASE_URL={{ .nuq_database_url | toJSON }}
DATABASE_URL={{ .database_url | toJSON }}
NUQ_RABBITMQ_URL={{ .nuq_rabbitmq_url | toJSON }}
{{ end }}
EOF
      }

      env {
        TZ = "Europe/Stockholm"

        PORT                  = "3002"
        HOST                  = "0.0.0.0"
        NODE_ENV              = "production"
        USE_DB_AUTHENTICATION = "false"
        REDIS_URL            = "redis://100.100.1.52:6379" #TODO consul name
        REDIS_RATE_LIMIT_URL = "redis://100.100.1.52:6379"
      }

      service {
        name     = "firecrawl"
        port     = "http"
        provider = "nomad"
        tags = [
          "traefik.enable=true",
          "traefik.http.routers.firecrawl.rule=Host(`firecrawl.private.2kb.zip`)",
          "traefik.http.routers.firecrawl.entrypoints=websecure-private",
          "traefik.http.routers.firecrawl.tls=true",
        ]

        check {
          name     = "api-http"
          type     = "http"
          path     = "/"
          interval = "15s"
          timeout  = "5s"

          check_restart {
            limit = 3
            grace = "60s"
          }
        }
      }

      logs {
        max_files     = 5
        max_file_size = 50
      }
    }
  }

}
