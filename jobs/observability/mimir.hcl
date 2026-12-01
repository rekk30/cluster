job "mimir" {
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
    value     = "oracle"
  }

  group "mimir" {
    count = 1

    volume "mimir_data" {
      type      = "host"
      source    = "mimir_data"
      read_only = false
    }

    network {
      port "http" {
        host_network = "tailscale"
        static       = 9009
      }

      port "grpc" {
        host_network = "tailscale"
        static       = 9096
      }
    }

    task "mimir" {
      logs {
        max_files     = 3
        max_file_size = 5
      }
      shutdown_delay = "10s"
      kill_timeout   = "30s"
      driver         = "docker"

      config {
        dns_servers = ["100.100.1.51", "100.100.1.52"]
        image       = "grafana/mimir:3.1.0@sha256:804c94deebdcbfdd1b01a3d79a26bcb2a54923b3c0b293031183008a257f99c5"
        args = [
          "-config.file=/local/mimir.yml",
          "-config.expand-env=true",
        ]
        ports = ["http", "grpc"]
      }

      template {
        destination = "secrets/app.env"
        env         = true
        change_mode = "restart"
        perms       = "0600"
        data        = <<-EOF
{{ with nomadVar "nomad/jobs/mimir" }}
RUSTFS_S3_ACCESS_KEY={{ .rustfs_s3_access_key | toJSON }}
RUSTFS_S3_SECRET_KEY={{ .rustfs_s3_secret_key | toJSON }}
{{ end }}
EOF
      }

      env {
      }

      volume_mount {
        volume      = "mimir_data"
        destination = "/var/lib/mimir"
        read_only   = false
      }

      template {
        destination = "local/mimir.yml"
        change_mode = "restart"
        data        = file("config/observability/mimir/mimir.yml")
      }

      resources {
        cpu        = 750
        memory     = 2048
        memory_max = 4096
      }

      service {
        name     = "mimir"
        port     = "http"
        provider = "consul"
        tags = [
          "traefik.enable=true",
          "traefik.http.routers.mimir.rule=Host(`mimir.private.2kb.zip`)",
          "traefik.http.routers.mimir.entrypoints=websecure-private",
          "traefik.http.routers.mimir.tls=true",
          "traefik.http.routers.mimir.middlewares=tinyauth@consulcatalog",
          "traefik.http.services.mimir.loadbalancer.server.port=9009",
          "metrics",
        ]

        check {
          type     = "http"
          path     = "/ready"
          interval = "10s"
          timeout  = "3s"
        }
      }
    }
  }
}
