job "grafana" {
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

  group "grafana" {
    count = 1

    volume "grafana_data" {
      type      = "host"
      source    = "grafana_data"
      read_only = false
    }

    network {
      port "http" {
        host_network = "tailscale"
        static       = 3000
      }
    }

    task "grafana" {
      logs {
        max_files     = 3
        max_file_size = 5
      }
      shutdown_delay = "10s"
      kill_timeout   = "30s"
      driver         = "docker"

      config {
        dns_servers  = ["100.100.1.51", "100.100.1.52"]
        image        = "grafana/grafana:13.0.1-security-01@sha256:2d1f9ae67c1778d33e291d4c3c759cd8b650e67491f02533499eb950e075eeb5"
        network_mode = "host"
        ports        = ["http"]
      }

      env {
        GF_SERVER_ROOT_URL                    = "https://grafana.private.2kb.zip"
        GF_PATHS_PROVISIONING                 = "/local/provisioning"
        GF_AUTH_DISABLE_LOGIN_FORM            = "true"
        GF_AUTH_ANONYMOUS_ENABLED             = "true"
        GF_AUTH_ANONYMOUS_ORG_ROLE            = "Admin"
        GF_AUTH_BASIC_ENABLED                 = "false"
        GF_USERS_ALLOW_SIGN_UP                = "false"
        GF_SECURITY_ALLOW_EMBEDDING           = "true"
        GF_ANALYTICS_REPORTING_ENABLED        = "false"
        GF_ANALYTICS_CHECK_FOR_UPDATES        = "false"
        GF_ANALYTICS_CHECK_FOR_PLUGIN_UPDATES = "false"
      }

      volume_mount {
        volume      = "grafana_data"
        destination = "/var/lib/grafana"
        read_only   = false
      }

      template {
        destination = "local/provisioning/datasources/datasources.yml"
        change_mode = "restart"
        data        = file("config/observability/grafana/provisioning/datasources/datasources.yml")
      }

      template {
        destination = "local/provisioning/dashboards/strata.yml"
        change_mode = "restart"
        data        = file("config/observability/grafana/provisioning/dashboards/strata.yml")
      }

      template {
        destination     = "local/dashboards/llm-gpu-operations.json"
        change_mode     = "restart"
        left_delimiter  = "<%"
        right_delimiter = "%>"
        data            = file("config/observability/grafana/dashboards/llm-gpu-operations.json")
      }

      resources {
        cpu        = 250
        memory     = 768
        memory_max = 768
      }

      service {
        name     = "grafana"
        port     = "http"
        provider = "consul"
        tags = [
          "traefik.enable=true",
          "traefik.http.routers.grafana.rule=Host(`grafana.private.2kb.zip`)",
          "traefik.http.routers.grafana.entrypoints=websecure-private",
          "traefik.http.routers.grafana.tls=true",
          "traefik.http.routers.grafana.middlewares=tinyauth@consulcatalog",
          "traefik.http.services.grafana.loadbalancer.server.port=3000",
          "metrics",
        ]

        check {
          type     = "http"
          path     = "/api/health"
          interval = "10s"
          timeout  = "2s"
        }
      }
    }
  }
}
