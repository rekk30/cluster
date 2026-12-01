job "chartdb" {
  namespace = "default"
  update {
    max_parallel = 1
    canary       = 0
    auto_revert  = true
  }
  datacenters = ["dc1"]
  type        = "service"

  group "chartdb" {
    count = 1

    constraint {
      attribute = "${meta.provider}"
      value     = "oracle"
    }

    network {
      mode = "bridge"

      port "http" {
        host_network = "tailscale"
        static       = 8080
        to           = 80
      }
    }

    task "chartdb" {
      shutdown_delay = "10s"
      kill_timeout   = "30s"
      driver         = "docker"

      config {
        image = "ghcr.io/chartdb/chartdb:1.20.1@sha256:9385f1a72174a2cdba27036127a98474a0c941c3c795dcc15149884c09834460"
        ports = ["http"]
      }

      template {
        destination = "secrets/chartdb.env"
        env         = true
        data        = <<-EOF
          OPENAI_API_KEY={{ with nomadVar "nomad/jobs/chartdb" }}{{ .litellm_api_key | toJSON }}{{ end }}
        EOF
      }

      # TODO fix
      env {
        OPENAI_API_ENDPOINT = "https://litellm.2kb.zip/v1"
        LLM_MODEL_NAME      = "qwopus36-27b-v2-mtp-q3_k_m-q8_0-57344-vision-gpu"
        HIDE_CHARTDB_CLOUD  = "true"
        DISABLE_ANALYTICS   = "true"
        TZ                  = "Europe/Stockholm"
      }

      resources {
        cpu        = 100
        memory     = 64
        memory_max = 256
      }

      service {
        name     = "chartdb"
        port     = "http"
        provider = "consul"
        tags = [
          "traefik.enable=true",
          "traefik.http.routers.chartdb.rule=Host(`chartdb.2kb.zip`)",
          "traefik.http.routers.chartdb.entrypoints=websecure",
          "traefik.http.routers.chartdb.tls=true",
          "traefik.http.routers.chartdb.middlewares=tinyauth@consulcatalog",
          "traefik.http.routers.chartdb.service=chartdb",
          "traefik.http.services.chartdb.loadbalancer.server.port=8080",
        ]

        check {
          name     = "chartdb-http"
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
