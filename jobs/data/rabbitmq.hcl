job "rabbitmq" {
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
    operator  = "="
    value     = "hostinger"
  }

  group "rabbitmq" {
    volume "rabbitmq_data" {
      type      = "host"
      source    = "rabbitmq_data"
      read_only = false
      attachment_mode = "file-system"
      access_mode     = "single-node-writer"
    }
    count = 1

    network {
      # Preserve the existing broker identity at the shared network scope.
      hostname = "790e7e8d639c"
      mode     = "bridge"

      port "amqp" {
        host_network = "tailscale"
        static       = 5673
        to           = 5672
      }

      port "management" {
        host_network = "tailscale"
        to           = 15672
      }

      port "metrics" {
        host_network = "tailscale"
        static       = 15692
        to           = 15692
      }
    }

    task "rabbitmq" {
      shutdown_delay = "10s"
      kill_timeout   = "60s"
      driver         = "docker"

      volume_mount {
        volume      = "rabbitmq_data"
        destination = "/var/lib/rabbitmq"
        read_only   = false
      }

      config {
        image   = "rabbitmq:3.13-management-alpine@sha256:606d8c0d6b3c18d1da9afc53bc7cdb2a8d5486df91b5a9830e9e07626c9ae281"
        ports   = ["amqp", "management", "metrics"]
        command = "sh"
        args = [
          "-c",
          "rabbitmq-plugins enable --offline rabbitmq_prometheus && rabbitmq-server",
        ]
      }

      template {
        destination = "secrets/app.env"
        env         = true
        change_mode = "restart"
        perms       = "0600"
        data        = <<-EOF
{{ with nomadVar "nomad/jobs/rabbitmq" }}
RABBITMQ_DEFAULT_PASS={{ .rabbitmq_default_pass | toJSON }}
{{ end }}
EOF
      }

      env {
        # Docker hostname is unavailable in a shared bridge namespace.
        # Preserve the existing Mnesia node identity without renaming its files.
        RABBITMQ_NODENAME     = "rabbit@790e7e8d639c"
        RABBITMQ_DEFAULT_USER = "firecrawl"
      }

      resources {
        cpu        = 300
        memory     = 768
        memory_max = 768
      }

      service {
        name     = "rabbitmq-amqp"
        port     = "amqp"
        provider = "nomad"

        check {
          name     = "rabbitmq-amqp"
          type     = "tcp"
          interval = "10s"
          timeout  = "3s"
        }
      }

      service {
        name     = "rabbitmq-management"
        port     = "management"
        provider = "nomad"
        tags = [
          "traefik.enable=true",
          "traefik.http.routers.rabbitmq.rule=Host(`rabbitmq.private.2kb.zip`)",
          "traefik.http.routers.rabbitmq.entrypoints=websecure-private",
          "traefik.http.routers.rabbitmq.tls=true",
          "traefik.http.routers.rabbitmq.middlewares=tinyauth@consulcatalog",
          "traefik.http.routers.rabbitmq.service=rabbitmq-management",
        ]

        check {
          name     = "rabbitmq-management"
          type     = "http"
          path     = "/"
          interval = "30s"
          timeout  = "10s"
        }
      }

      service {
        name     = "rabbitmq-metrics"
        port     = "metrics"
        provider = "nomad"
        tags     = ["metrics"]

        check {
          name     = "rabbitmq-metrics"
          type     = "http"
          path     = "/metrics"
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
