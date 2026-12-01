job "rick-tts" {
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

  group "rick-tts" {
    volume "rick_tts_data" {
      type      = "host"
      source    = "rick_tts_data"
      read_only = false
    }
    count = 1

    network {
      mode = "bridge"

      port "http" {
        host_network = "tailscale"
        to           = 8080
      }
    }

    task "app" {
      shutdown_delay = "10s"
      kill_timeout   = "30s"
      driver         = "docker"

      volume_mount {
        volume      = "rick_tts_data"
        destination = "/data"
        read_only   = false
      }

      config {
        image      = "registry.private.2kb.zip/rick-tts:latest@sha256:45a087f63a2f0f2bcda516c6f9d3f52a1600468d3e38338cb0563cc5504b89fa"
        force_pull = true
        ports      = ["http"]
      }

      template {
        destination = "secrets/rick-tts.env"
        env         = true
        data        = <<-EOF
OWNER_TELEGRAM_ID={{ with nomadVar "nomad/jobs/rick-tts" }}{{ .owner_telegram_id | toJSON }}{{ end }}
TELEGRAM_API_ID={{ with nomadVar "nomad/jobs/rick-tts" }}{{ .telegram_api_id | toJSON }}{{ end }}
TELEGRAM_API_HASH={{ with nomadVar "nomad/jobs/rick-tts" }}{{ .telegram_api_hash | toJSON }}{{ end }}
TELEGRAM_BOT_TOKEN={{ with nomadVar "nomad/jobs/rick-tts" }}{{ .telegram_bot_token | toJSON }}{{ end }}
LITELLM_API_KEY={{ with nomadVar "nomad/jobs/rick-tts" }}{{ .litellm_api_key | toJSON }}{{ end }}
EOF
      }

      env {
        APP_URL          = "https://rick-tts.bot.2kb.zip"
        LITELLM_BASE_URL = "http://100.100.1.51:4000/v1"
        TELEGRAM_SESSION = "/data/telegram-user.session"
        TZ               = "Europe/Stockholm"
      }

      resources {
        cpu        = 100
        memory     = 192
        memory_max = 512
      }

      service {
        name     = "rick-tts"
        port     = "http"
        provider = "nomad"
        tags = [
          "traefik.enable=true",
          "traefik.http.routers.rick-tts.rule=Host(`rick-tts.bot.2kb.zip`)",
          "traefik.http.routers.rick-tts.entrypoints=websecure",
          "traefik.http.routers.rick-tts.tls=true",
        ]

        check {
          name     = "rick-tts-health"
          type     = "http"
          path     = "/health"
          interval = "15s"
          timeout  = "5s"
        }
      }

      logs {
        max_files     = 5
        max_file_size = 20
      }
    }
  }
}
