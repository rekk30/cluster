job "f1" {
  namespace = "default"
  update {
    max_parallel = 1
    canary       = 0
    auto_revert  = true
  }
  datacenters = ["dc1"]
  type        = "service"

  constraint {
    attribute = "${meta.provider}"
    value     = "oracle"
  }

  group "f1" {
    network {
      port "http" {
        host_network = "tailscale"
        static       = 4463
      }
    }

    task "api" {
      logs {
        max_files     = 3
        max_file_size = 5
      }
      shutdown_delay = "10s"
      kill_timeout   = "30s"
      driver         = "docker"

      config {
        image   = "registry.private.2kb.zip/f1-api-fixed:2026@sha256:da191f52271f6d1761f935bdb905a880633476814937fe0cefce6796e6965b4a"
        ports   = ["http"]
        command = "python"
        args    = ["-m", "uvicorn", "main:app", "--host", "0.0.0.0", "--port", "4463", "--workers", "2"]
      }

      env {
        TIMEZONE     = "Europe/Stockholm"
        TZ           = "Europe/Stockholm"
        TRACK_COLOUR = "#e5d486"
        EVENT_DETAIL = "main"
      }

      resources {
        cpu        = 200
        memory     = 512
        memory_max = 1024
      }

      service {
        name     = "f1-api"
        port     = "http"
        provider = "nomad"

        check {
          type     = "http"
          path     = "/f1/next_race/"
          interval = "30s"
          timeout  = "5s"
        }

        tags = [
          "traefik.enable=true",
          "traefik.http.routers.f1.rule=Host(`f1.private.2kb.zip`)",
          "traefik.http.routers.f1.entrypoints=websecure-private",
          "traefik.http.routers.f1.tls=true",
          "traefik.http.services.f1.loadbalancer.server.port=4463",
        ]
      }
    }
  }
}
