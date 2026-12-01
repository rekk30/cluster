job "open-webui" {
  namespace = "default"
  update {
    max_parallel = 1
    canary       = 0
    auto_revert  = false
  }
  datacenters = ["dc1"]
  type        = "service"

  group "open-webui" {
    count = 1

    constraint {
      attribute = "${meta.provider}"
      value     = "hostinger"
    }

    volume "open_webui_data" {
      type      = "host"
      read_only = false
      source    = "open_webui_data"
    }

    network {
      mode = "bridge"

      port "http" {
        host_network = "tailscale"
        static       = 3000
        to           = 8080
      }
    }

    task "open-webui" {
      shutdown_delay = "10s"
      kill_timeout   = "30s"
      driver         = "docker"

      volume_mount {
        volume      = "open_webui_data"
        destination = "/app/backend/data"
        read_only   = false
      }

      config {
        image = "ghcr.io/open-webui/open-webui:main@sha256:74093dadc9c6aabc23987a74fd8c2fb8d995b1a5b22e83b0036fb9d6af590e8c"
        ports = ["http"]
      }

      template {
        destination = "secrets/app.env"
        env         = true
        change_mode = "restart"
        perms       = "0600"
        data        = <<-EOF
WEBUI_SECRET_KEY={{ with nomadVar "nomad/jobs/open-webui" }}{{ .webui_secret_key | toJSON }}{{ end }}
{{ with nomadVar "nomad/jobs/open-webui" }}
OPENAI_API_KEY={{ .openai_api_key | toJSON }}
{{ end }}
EOF
      }

      env {
        TZ        = "Europe/Stockholm"
        WEBUI_URL = "https://open-webui.private.2kb.zip"

        ENABLE_OPENAI_API   = "true"
        OPENAI_API_BASE_URL = "https://litellm.2kb.zip/v1"
        # Signup stays off after bootstrap; first admin needs ENABLE_INITIAL_ADMIN_SIGNUP.
        ENABLE_SIGNUP               = "false"
        ENABLE_OAUTH_SIGNUP         = "false"
        ENABLE_LOGIN_FORM           = "true"
        ENABLE_INITIAL_ADMIN_SIGNUP = "true"

        # Optional: point at a remote Ollama or OpenAI-compatible endpoint in the WebUI admin UI.
        # OLLAMA_BASE_URL = "http://100.100.1.100:11434"
      }

      resources {
        cpu        = 300
        memory     = 1024
        memory_max = 3072
      }

      service {
        name     = "open-webui"
        port     = "http"
        provider = "nomad"
        tags = [
          "traefik.enable=true",
          "traefik.http.routers.open-webui.rule=Host(`open-webui.private.2kb.zip`)",
          "traefik.http.routers.open-webui.entrypoints=websecure-private",
          "traefik.http.routers.open-webui.tls=true",
          "traefik.http.routers.open-webui.middlewares=tinyauth@consulcatalog",
          "traefik.http.routers.open-webui.service=open-webui",
          "traefik.http.services.open-webui.loadbalancer.server.port=3000",
        ]

        check {
          name     = "open-webui-http"
          type     = "http"
          path     = "/health"
          interval = "30s"
          timeout  = "10s"
        }
      }

      logs {
        max_files     = 5
        max_file_size = 50
      }
    }
  }
}
