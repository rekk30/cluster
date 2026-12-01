job "dbx" {
  namespace = "default"
  update {
    max_parallel = 1
    canary       = 0
    auto_revert  = false
  }
  datacenters = ["dc1"]
  type        = "service"

  group "dbx" {
    count = 1

    constraint {
      attribute = "${meta.provider}"
      value     = "oracle"
    }

    volume "dbx_data" {
      type      = "host"
      source    = "dbx_data"
      read_only = false
    }

    network {
      mode = "host"

      port "http" {
        host_network = "tailscale"
        static       = 4224
      }
    }

    task "dbx" {
      shutdown_delay = "10s"
      kill_timeout   = "30s"
      driver         = "docker"

      config {
        image        = "t8y2/dbx:0.5.69@sha256:08be42d6e8abeeac630c82908cf02b1cb6def9808b8c68fb5edafa49b1a9d678"
        network_mode = "host"
        ports        = ["http"]
      }

      volume_mount {
        volume      = "dbx_data"
        destination = "/app/data"
        read_only   = false
      }

      # TinyAuth is DBX's access control; do not expose a second login prompt.
      env {
        DBX_DISABLE_PASSWORD = "1"
        DBX_DATA_DIR         = "/app/data"
        DBX_PORT             = "4224"
        TZ                   = "Europe/Stockholm"
      }

      resources {
        cpu        = 100
        memory     = 128
        memory_max = 512
      }

      service {
        name     = "dbx"
        port     = "http"
        provider = "consul"
        tags = [
          "traefik.enable=true",
          "traefik.http.routers.dbx.rule=Host(`dbx.2kb.zip`)",
          "traefik.http.routers.dbx.entrypoints=websecure",
          "traefik.http.routers.dbx.tls=true",
          "traefik.http.routers.dbx.middlewares=tinyauth@consulcatalog",
          "traefik.http.routers.dbx.service=dbx",
          "traefik.http.services.dbx.loadbalancer.server.port=4224",
        ]

        check {
          name     = "dbx-auth-check"
          type     = "http"
          path     = "/api/auth/check"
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
