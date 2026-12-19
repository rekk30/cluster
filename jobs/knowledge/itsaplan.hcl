job "itsaplan" {
  namespace = "default"
  update {
    max_parallel      = 1
    canary            = 0
    auto_revert       = true
    min_healthy_time  = "30s"
    healthy_deadline  = "10m"
    progress_deadline = "20m"
  }
  datacenters = ["dc1"]
  type        = "service"

  constraint {
    attribute = "${node.unique.name}"
    operator  = "="
    value     = "macbook16"
  }

  group "itsaplan" {
    count          = 1
    shutdown_delay = "10s"

    disconnect {
      lost_after = "1h"
    }

    network {
      mode = "bridge"

      port "web" {
        host_network = "tailscale"
        static       = 8084
        to           = 3001
      }

      port "api" {
        host_network = "tailscale"
        static       = 8085
        to           = 3000
      }
    }

    task "api" {
      logs {
        max_files     = 5
        max_file_size = 20
      }
      shutdown_delay = "10s"
      kill_timeout   = "30s"
      driver         = "docker"

      config {
        image   = "ghcr.io/croffasia/itsaplan-api:2.0.0@sha256:824b702898ab8f757871051f401f1439a419712015088fe7ab6f91dcd65952db"
        ports   = ["api"]
        command = "bun"
        args    = ["run", "apps/api/src/index.ts"]
      }

      template {
        destination = "secrets/itsaplan-api.env"
        env         = true
        change_mode = "restart"
        perms       = "0600"
        data        = <<-EOF
{{ with nomadVar "nomad/jobs/itsaplan" }}
DATABASE_URL={{ .database_url | toJSON }}
BETTER_AUTH_SECRET={{ .better_auth_secret | toJSON }}
APP_ENCRYPTION_KEY={{ .app_encryption_key | toJSON }}
S3_ACCESS_KEY_ID={{ .s3_access_key_id | toJSON }}
S3_SECRET_ACCESS_KEY={{ .s3_secret_access_key | toJSON }}
{{ end }}
        EOF
      }

      env {
        NODE_ENV           = "production"
        API_PORT           = "3000"
        API_URL            = "https://plan.2kb.zip/api"
        APP_URL            = "https://plan.2kb.zip"
        S3_ENDPOINT        = "http://100.100.1.51:9000"
        S3_BUCKET          = "itsaplan"
        S3_REGION          = "us-east-1"
        TELEMETRY_DISABLED = "1"
      }

      resources {
        cpu        = 1500
        memory     = 1024
        memory_max = 4096
      }

      service {
        name     = "itsaplan-api"
        port     = "api"
        provider = "nomad"
        tags     = ["api"]

        check {
          name     = "itsaplan-api-health"
          type     = "http"
          path     = "/"
          interval = "30s"
          timeout  = "5s"
        }
      }
    }

    task "worker" {
      logs {
        max_files     = 5
        max_file_size = 20
      }
      shutdown_delay = "10s"
      kill_timeout   = "30s"
      driver         = "docker"

      config {
        image = "ghcr.io/croffasia/itsaplan-worker:2.0.0@sha256:1eeb11b41b2ad98245f38e4c7ef9c7ca05644a84c7a6cffecde751816c6d33a4"
      }

      template {
        destination = "secrets/itsaplan-worker.env"
        env         = true
        change_mode = "restart"
        perms       = "0600"
        data        = <<-EOF
{{ with nomadVar "nomad/jobs/itsaplan" }}
DATABASE_URL={{ .database_url | toJSON }}
APP_ENCRYPTION_KEY={{ .app_encryption_key | toJSON }}
S3_ACCESS_KEY_ID={{ .s3_access_key_id | toJSON }}
S3_SECRET_ACCESS_KEY={{ .s3_secret_access_key | toJSON }}
{{ end }}
        EOF
      }

      env {
        NODE_ENV           = "production"
        S3_ENDPOINT        = "http://100.100.1.51:9000"
        S3_BUCKET          = "itsaplan"
        S3_REGION          = "us-east-1"
        TELEMETRY_DISABLED = "1"
      }

      resources {
        cpu        = 1500
        memory     = 1024
        memory_max = 4096
      }
    }

    task "web" {
      logs {
        max_files     = 5
        max_file_size = 20
      }
      shutdown_delay = "10s"
      kill_timeout   = "30s"
      driver         = "docker"

      config {
        image = "ghcr.io/croffasia/itsaplan-web:2.0.0@sha256:8946afa4102e0ff8f5d72d67a0b3a223c71e7d414376ab94fea20086ea4bc0a3"
        ports = ["web"]
      }

      env {
        NODE_ENV        = "production"
        PORT            = "3001"
        HOSTNAME        = "0.0.0.0"
        API_URL         = "https://plan.2kb.zip/api"
        SERVICE_URL_API = "http://127.0.0.1:3000"
      }

      resources {
        cpu        = 1500
        memory     = 1024
        memory_max = 4096
      }

      service {
        name     = "itsaplan-web"
        port     = "web"
        provider = "nomad"
        tags     = ["http"]

        check {
          name     = "itsaplan-web-health"
          type     = "http"
          path     = "/login"
          interval = "30s"
          timeout  = "5s"
        }
      }
    }
  }
}
