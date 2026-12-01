job "flashrank" {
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
    operator  = "="
    value     = "oracle"
  }

  group "flashrank" {
    count = 1

    network {
      mode = "bridge"

      port "http" {
        host_network = "tailscale"
        static       = 18084
        to           = 8000
      }
    }

    task "flashrank" {
      shutdown_delay = "10s"
      kill_timeout   = "30s"
      driver         = "docker"

      config {
        image      = "registry.private.2kb.zip/flashrank-reranker:cpu-multi-2026-10-06@sha256:fe00af2a3df710baad4a615ecc0431e0a870fe771fc010dbaefc48296b0c5f7a"
        ports      = ["http"]
        force_pull = true
      }

      env {
        TZ                  = "Europe/Stockholm"
        FLASHRANK_VARIANT   = "cpu"
        FLASHRANK_MODEL     = "ms-marco-MiniLM-L12-v2"
        FLASHRANK_IMAGE_REV = "20260617-metrics"
      }

      resources {
        cpu        = 1000
        memory     = 3072
        memory_max = 16384
      }

      service {
        name     = "flashrank"
        port     = "http"
        provider = "nomad"
        tags = [
          "traefik.enable=true",
          "traefik.http.routers.flashrank.rule=Host(`rerank.private.2kb.zip`)",
          "traefik.http.routers.flashrank.entrypoints=websecure-private",
          "traefik.http.routers.flashrank.tls=true",
          "traefik.http.routers.flashrank.service=flashrank",
          "metrics",
        ]

        check {
          name     = "flashrank-health"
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
