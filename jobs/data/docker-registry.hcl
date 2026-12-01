job "docker-registry" {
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

  group "registry" {
    volume "registry_data" {
      type      = "host"
      source    = "registry_data"
      read_only = false
    }
    count = 1

    network {
      port "registry" {
        host_network = "tailscale"
        static       = 5000
      }
    }

    task "registry" {
      logs {
        max_files     = 3
        max_file_size = 5
      }
      shutdown_delay = "10s"
      kill_timeout   = "30s"
      driver         = "docker"

      volume_mount {
        volume      = "registry_data"
        destination = "/var/lib/registry"
        read_only   = false
      }

      config {
        image = "registry:3@sha256:325b4b29b041e82803abeb703e201655e4e23ab83264ec1a7c9ddb0a5b14a6e0"
        ports = ["registry"]
      }

      template {
        destination = "secrets/app.env"
        env         = true
        change_mode = "restart"
        perms       = "0600"
        data        = <<-EOF
{{ with nomadVar "nomad/jobs/docker-registry" }}
REGISTRY_STORAGE_S3_ACCESSKEY={{ .registry_storage_s3_accesskey | toJSON }}
REGISTRY_STORAGE_S3_SECRETKEY={{ .registry_storage_s3_secretkey | toJSON }}
{{ end }}
EOF
      }

      env {
        REGISTRY_LOG_LEVEL          = "debug"
        REGISTRY_LOG_FORMATTER      = "text"
        REGISTRY_LOG_FIELDS_SERVICE = "registry"
        REGISTRY_HTTP_ADDR          = ":5000"
        REGISTRY_STORAGE            = "s3"
        REGISTRY_STORAGE_S3_REGION  = "us-east-1"
        REGISTRY_STORAGE_S3_BUCKET  = "docker-registry"

        REGISTRY_STORAGE_S3_REGIONENDPOINT                     = "http://100.100.1.51:9000" #TODO Consul names
        REGISTRY_STORAGE_S3_SECURE                             = "false"
        REGISTRY_STORAGE_S3_FORCEPATHSTYLE                     = "true"
        REGISTRY_STORAGE_DELETE_ENABLED                        = "true"
        REGISTRY_HTTP_HEADERS_Access-Control-Allow-Origin      = "[https://registry-ui.private.2kb.zip]"
        REGISTRY_HTTP_HEADERS_Access-Control-Allow-Methods     = "[GET, HEAD, OPTIONS]"
        REGISTRY_HTTP_HEADERS_Access-Control-Allow-Headers     = "[Authorization, Accept, Cache-Control]"
        REGISTRY_HTTP_HEADERS_Access-Control-Expose-Headers    = "[Docker-Content-Digest, Content-Length]"
        REGISTRY_HTTP_HEADERS_Access-Control-Allow-Credentials = "[true]"
      }

      resources {
        cpu        = 100
        memory     = 64
        memory_max = 256
      }

      service {
        name     = "registry"
        port     = "registry"
        provider = "consul"
        tags = [
          "traefik.enable=true",
          "traefik.http.routers.registry.rule=Host(`registry.private.2kb.zip`)",
          "traefik.http.routers.registry.entrypoints=websecure-private",
          "traefik.http.routers.registry.tls=true",
          "traefik.http.routers.registry.middlewares=registry-cors@file",
        ]

        check {
          type     = "http"
          path     = "/v2/"
          interval = "15s"
          timeout  = "5s"
        }
      }
    }
  }

}
