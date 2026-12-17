job "edge-services" {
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

  group "traefik" {
    shutdown_delay = "10s"
    count          = 1

    volume "traefik_config" {
      type      = "host"
      read_only = true
      source    = "traefik_config"
    }

    volume "traefik_runtime" {
      type      = "host"
      read_only = false
      source    = "traefik_runtime"
    }

    volume "traefik_log" {
      type      = "host"
      read_only = false
      source    = "traefik_log"
    }

    network {
      port "https" {
        static = 443
      }
      port "metrics" {
        static = 9002
      }
    }

    task "traefik" {
      kill_timeout = "30s"
      logs {
        max_files     = 3
        max_file_size = 5
      }
      driver = "docker"

      template {
        destination = "secrets/app.env"
        env         = true
        change_mode = "restart"
        perms       = "0600"
        data        = <<-EOF
{{/* Cloudflare token for the ACME DNS-01 wildcard resolver. */}}
{{ with nomadVar "nomad/jobs/edge-services" }}
CLOUDFLARE_DNS_API_TOKEN={{ .cloudflare_dns_api_token | toJSON }}
{{ end }}
EOF
      }

      template {
        destination = "secrets/basic_auth.users"
        change_mode = "restart"
        perms       = "0600"
        data        = <<-EOF
{{ with nomadVar "nomad/jobs/edge-services" }}{{ .basic_auth_users }}{{ end }}
EOF
      }

      volume_mount {
        volume      = "traefik_config"
        destination = "/etc/traefik"
        read_only   = true
      }

      volume_mount {
        volume      = "traefik_runtime"
        destination = "/var/lib/traefik"
        read_only   = false
      }


      volume_mount {
        volume      = "traefik_log"
        destination = "/var/log/traefik"
        read_only   = false
      }

      config {
        image = "traefik:v3.6.25@sha256:31267173a15b4944e797a76ffd9c419707c8d8b32fe5b610f80cd0cfa05f372d"
        args = [
          "--configFile=/etc/traefik/traefik-static.yaml",
        ]

        network_mode = "host"
        cap_add      = ["NET_BIND_SERVICE"]
      }

      resources {
        cpu        = 300
        memory     = 256
        memory_max = 1024
      }

    }

    service {
      name     = "traefik-metrics"
      port     = "metrics"
      provider = "nomad"
      check {
        type     = "http"
        path     = "/metrics"
        interval = "10s"
        timeout  = "2s"
      }
    }
  } # group "traefik"

}
