job "loki" {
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

  group "loki" {
    count = 1

    volume "loki_data" {
      type      = "host"
      source    = "loki_data"
      read_only = false
    }

    network {
      port "http" {
        host_network = "tailscale"
        static       = 3100
      }
    }

    task "loki" {
      logs {
        max_files     = 3
        max_file_size = 5
      }
      shutdown_delay = "10s"
      kill_timeout   = "30s"
      driver         = "docker"

      config {
        dns_servers = ["100.100.1.51", "100.100.1.52"] #TODO consul names
        image       = "grafana/loki:3.7.2@sha256:191d4fdfb7264f16989f0a57f320872620a5a7c2ceeec6229212c4190ec49b86"
        args = [
          "-config.file=/local/loki.yml",
          "-config.expand-env=true",
        ]
        ports = ["http"]
      }

      template {
        destination = "secrets/app.env"
        env         = true
        change_mode = "restart"
        perms       = "0600"
        data        = <<-EOF
{{ with nomadVar "nomad/jobs/loki" }}
RUSTFS_S3_ACCESS_KEY={{ .rustfs_s3_access_key | toJSON }}
RUSTFS_S3_SECRET_KEY={{ .rustfs_s3_secret_key | toJSON }}
{{ end }}
EOF
      }

      env {
      }

      volume_mount {
        volume      = "loki_data"
        destination = "/var/lib/loki"
        read_only   = false
      }

      template {
        destination = "local/loki.yml"
        change_mode = "restart"
        data        = file("config/observability/loki/loki.yml")
      }

      resources {
        cpu        = 500
        memory     = 512
        memory_max = 2048
      }

      service {
        name     = "loki"
        port     = "http"
        provider = "consul"
        tags = [
          "traefik.enable=true",
          "traefik.http.routers.loki.rule=Host(`loki.private.2kb.zip`)",
          "traefik.http.routers.loki.entrypoints=websecure-private",
          "traefik.http.routers.loki.tls=true",
          "traefik.http.routers.loki.middlewares=tinyauth@consulcatalog",
          "traefik.http.services.loki.loadbalancer.server.port=3100",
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
