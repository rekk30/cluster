job "rustfs" {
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

  group "rustfs" {
    count = 1

    volume "rustfs_data" {
      type      = "host"
      source    = "rustfs_data"
      read_only = false
    }

    volume "rustfs_logs" {
      type      = "host"
      source    = "rustfs_logs"
      read_only = false
    }

    network {
      port "s3" {
        host_network = "tailscale"
        static       = 9000
      }

      port "console" {
        host_network = "tailscale"
        static       = 9001
      }
    }

    task "rustfs" {
      logs {
        max_files     = 3
        max_file_size = 5
      }
      shutdown_delay = "10s"
      kill_timeout   = "60s"
      driver         = "docker"

      config {
        image = "rustfs/rustfs:latest@sha256:8cc9801755448b71a786705ce76692c77e14936cccd87cf2fc31842e58f4d1ff"
        ports = ["s3", "console"]
      }

      template {
        destination = "secrets/app.env"
        env         = true
        change_mode = "restart"
        perms       = "0600"
        data        = <<-EOF
{{ with nomadVar "nomad/jobs/rustfs" }}
RUSTFS_ACCESS_KEY={{ .rustfs_access_key | toJSON }}
RUSTFS_SECRET_KEY={{ .rustfs_secret_key | toJSON }}
{{ end }}
EOF
      }

      env {
      }

      volume_mount {
        volume      = "rustfs_data"
        destination = "/data"
        read_only   = false
      }

      volume_mount {
        volume      = "rustfs_logs"
        destination = "/logs"
        read_only   = false
      }

      resources {
        cpu        = 750
        memory     = 2048
        memory_max = 2048
      }

      service {
        name     = "rustfs-s3"
        port     = "s3"
        provider = "consul"
        tags = [
          "traefik.enable=true",
          "traefik.http.routers.rustfs-s3.rule=Host(`rustfs.private.2kb.zip`)",
          "traefik.http.routers.rustfs-s3.entrypoints=websecure-private",
          "traefik.http.routers.rustfs-s3.tls=true",
          "traefik.http.routers.rustfs-s3.middlewares=tinyauth@consulcatalog",
          "traefik.http.services.rustfs-s3.loadbalancer.server.port=9000",
        ]

        check {
          type     = "tcp"
          interval = "10s"
          timeout  = "2s"
        }
      }

      service {
        name     = "rustfs-console"
        port     = "console"
        provider = "consul"
        tags = [
          "traefik.enable=true",
          "traefik.http.routers.rustfs-console.rule=Host(`rustfs-console.private.2kb.zip`)", #TODO change to something better
          "traefik.http.routers.rustfs-console.entrypoints=websecure-private",
          "traefik.http.routers.rustfs-console.tls=true",
          "traefik.http.routers.rustfs-console.middlewares=tinyauth@consulcatalog",
          "traefik.http.services.rustfs-console.loadbalancer.server.port=9001",
        ]

        check {
          type     = "tcp"
          interval = "10s"
          timeout  = "2s"
        }
      }
    }
  }
}
