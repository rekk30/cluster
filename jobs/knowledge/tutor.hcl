job "tutor" {
  namespace = "default"
  update {
    max_parallel = 1
    canary       = 0
    auto_revert  = false
  }
  datacenters = ["dc1"]
  type        = "service"

  group "tutor" {
    count = 1

    constraint {
      attribute = "${node.unique.name}"
      value     = "macbook16"
    }

    volume "tutor_data" {
      type      = "host"
      read_only = false
      source    = "tutor_data"
    }

    network {
      mode = "bridge"

      port "http" {
        host_network = "tailscale"
        static       = 3782
        to           = 3782
      }
    }

    task "deeptutor" {
      shutdown_delay = "10s"
      kill_timeout   = "30s"
      driver         = "docker"

      volume_mount {
        volume      = "tutor_data"
        destination = "/app/data"
        read_only   = false
      }

      config {
        image      = "ghcr.io/hkuds/deeptutor:1.6.15@sha256:602d5dfbac7430e364069ac6672642cb0d764e046d189bf596d9ddc6b775c535"
        force_pull = false
        ports      = ["http"]
      }

      env {
        TZ = "Europe/Stockholm"
      }

      resources {
        cpu        = 1000
        memory     = 2048
        memory_max = 4096
      }

      service {
        name     = "tutor"
        port     = "http"
        provider = "nomad"
        tags = [
          "traefik.enable=true",

          "traefik.http.routers.tutor.rule=Host(`tutor.private.2kb.zip`)",
          "traefik.http.routers.tutor.entrypoints=websecure-private",
          "traefik.http.routers.tutor.tls=true",
          "traefik.http.routers.tutor.middlewares=tinyauth@consulcatalog",
          "traefik.http.routers.tutor.service=tutor",
          "traefik.http.services.tutor.loadbalancer.server.port=3782",
        ]

        check {
          name     = "tutor-http"
          type     = "http"
          path     = "/"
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
