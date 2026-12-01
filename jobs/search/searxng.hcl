job "searxng" {
  namespace = "default"
  update {
    max_parallel = 1
    canary       = 0
    auto_revert  = false
  }
  datacenters = ["dc1"]
  type        = "service"

  constraint {
    attribute = "${node.unique.name}"
    operator  = "="
    value     = "ampere1"
  }

  group "searxng" {
    volume "searxng_config" {
      type      = "host"
      source    = "searxng_config"
      read_only = false
    }
    volume "searxng_cache" {
      type      = "host"
      source    = "searxng_cache"
      read_only = false
    }
    count = 1

    network {
      mode = "bridge"

      port "http" {
        host_network = "tailscale"
        static       = 18083
        to           = 8080
      }
    }

    task "searxng" {
      shutdown_delay = "10s"
      kill_timeout   = "30s"
      driver         = "docker"

      volume_mount {
        volume      = "searxng_config"
        destination = "/etc/searxng"
        read_only   = false
      }
      volume_mount {
        volume      = "searxng_cache"
        destination = "/var/cache/searxng"
        read_only   = false
      }

      config {
        image      = "docker.io/searxng/searxng:latest@sha256:c642712fcedcdaa78fac44f71eada86aff510745826ba1bd1a368211fea2ce7f"
        force_pull = true
        ports      = ["http"]
        volumes    = ["local/settings.yml:/etc/searxng/settings.yml"]
      }

      env {
        TZ               = "Europe/Stockholm"
        SEARXNG_BASE_URL = "https://searxng.private.2kb.zip/"
      }

      template {
        destination = "local/settings.yml"
        change_mode = "restart"
        perms       = "0600"
        data        = file("config/search/searxng/settings.yml.tmpl")
      }

      resources {
        cpu        = 1000
        memory     = 1024
        memory_max = 1536
      }

      service {
        name     = "searxng"
        port     = "http"
        provider = "nomad"
        tags = [
          "traefik.enable=true",
          "traefik.http.routers.searxng.rule=Host(`searxng.private.2kb.zip`)",
          "traefik.http.routers.searxng.entrypoints=websecure-private",
          "traefik.http.routers.searxng.tls=true",
          "traefik.http.routers.searxng.service=searxng",
        ]

        check {
          name     = "searxng-http"
          type     = "http"
          path     = "/healthz"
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
