job "glance" { #TODO Rename to dynacat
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
    value     = "hostinger"
  }

  group "glance" {
    count = 1

    network {
      port "http" {
        host_network = "tailscale"
        static       = 8080
      }
    }

    volume "glance_config" {
      type      = "host"
      read_only = true
      source    = "glance_config"
    }

    volume "glance_assets" {
      type      = "host"
      read_only = true
      source    = "glance_assets"
    }

    task "glance" {
      logs {
        max_files     = 3
        max_file_size = 5
      }
      shutdown_delay = "10s"
      kill_timeout   = "30s"
      driver         = "docker"

      volume_mount {
        volume      = "glance_config"
        destination = "/app/config"
        read_only   = true
      }

      volume_mount {
        volume      = "glance_assets"
        destination = "/app/assets"
        read_only   = true
      }

      config {
        image = "panonim/dynacat:2.4.0@sha256:0e72cb661e75b8f037da06b81025ed0a017cd99ddced19dd7e41a0a2fc6b5ca8"
        ports = ["http"]
      }

      template {
        destination = "secrets/app.env"
        env         = true
        change_mode = "restart"
        perms       = "0600"
        data        = <<-EOF
{{ with nomadVar "nomad/jobs/glance" }}
TAILSCALE_API_KEY={{ .tailscale_api_key | toJSON }}
PLEX_TOKEN={{ .plex_token | toJSON }}
QBITTORRENT_PASSWORD={{ .qbittorrent_password | toJSON }}
{{ end }}
EOF
      }

      env {
        TZ = "Europe/Stockholm"
      }

      resources {
        cpu        = 100
        memory     = 128
        memory_max = 256
      }

      service {
        check {
          name     = "glance-ready"
          type     = "tcp"
          interval = "10s"
          timeout  = "2s"
        }
        name     = "glance"
        port     = "http"
        provider = "nomad"
        tags = [
          "traefik.enable=true",
          "traefik.http.routers.glance.rule=Host(`2kb.zip`)",
          "traefik.http.routers.glance.entrypoints=websecure",
          "traefik.http.routers.glance.tls=true",
          "traefik.http.routers.glance.middlewares=tinyauth@consulcatalog",
          "traefik.http.services.glance.loadbalancer.server.port=8080",
        ]
      }
    }
  }
}
