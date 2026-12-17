job "penpot" {
  namespace = "default"
  update {
    max_parallel     = 1
    canary           = 0
    auto_revert      = true
    min_healthy_time = "30s"
    healthy_deadline = "10m"
    progress_deadline = "20m"
  }
  datacenters = ["dc1"]
  type        = "service"

  constraint {
    attribute = "${node.unique.name}"
    operator  = "="
    value     = "macbook16"
  }

  group "penpot" {
    count          = 1
    shutdown_delay = "10s"

    disconnect {
      lost_after = "1h"
    }

    network {
      mode = "bridge"

      port "http" {
        host_network = "tailscale"
        static       = 8083
        to           = 8080
      }

      port "backend" {
        static = 6060
        to     = 6060
      }

      port "exporter" {
        static = 6061
        to     = 6061
      }
    }

    task "frontend" {
      logs {
        max_files     = 5
        max_file_size = 20
      }
      shutdown_delay = "10s"
      kill_timeout   = "30s"
      driver         = "docker"

      config {
        image = "penpotapp/frontend:2.20.0@sha256:a8dbddd09a181eaa0c65e3f644d414c266c06174afd43567759a2076b9c6e5d2"
        ports = ["http"]
      }

      env {
        PENPOT_PUBLIC_URI   = "https://penpot.2kb.zip"
        PENPOT_BACKEND_URI  = "http://127.0.0.1:6060"
        PENPOT_EXPORTER_URI = "http://127.0.0.1:6061"
        PENPOT_MCP_URI      = "http://100.96.114.116:4401"
        PENPOT_MCP_URI_WS   = "http://100.96.114.116:4402"
        PENPOT_FLAGS        = "disable-registration enable-login-with-oidc enable-oidc-registration disable-login-with-password disable-email-verification enable-log-invitation-tokens enable-access-tokens disable-onboarding disable-google-fonts-provider enable-mcp disable-admin-console"
        PENPOT_OIDC_NAME    = "Pocket ID"
        TZ                  = "Europe/Stockholm"
      }

      resources {
        cpu        = 1000
        memory     = 512
        memory_max = 1024
      }

      service {
        name     = "penpot"
        port     = "http"
        provider = "nomad"
        tags     = ["http", "design"]

        check {
          name     = "penpot-http"
          type     = "http"
          path     = "/"
          interval = "30s"
          timeout  = "10s"
        }
      }
    }

    task "backend" {
      logs {
        max_files     = 5
        max_file_size = 20
      }
      shutdown_delay = "10s"
      kill_timeout   = "60s"
      driver         = "docker"

      config {
        image = "penpotapp/backend:2.20.0@sha256:a2d70713267e46a8d196b2993ef94d194335ef3eb9c81266640a0142a3defaa9"
        ports = ["backend"]
      }

      template {
        destination = "secrets/penpot.env"
        env         = true
        change_mode = "restart"
        perms       = "0600"
        data        = <<-EOF
{{ with nomadVar "nomad/jobs/penpot" }}
PENPOT_DATABASE_URI={{ .database_uri | toJSON }}
PENPOT_DATABASE_PASSWORD={{ .database_password | toJSON }}
PENPOT_SECRET_KEY={{ .secret_key | toJSON }}
PENPOT_OIDC_CLIENT_ID={{ .oidc_client_id | toJSON }}
PENPOT_OIDC_CLIENT_SECRET={{ .oidc_client_secret | toJSON }}
AWS_ACCESS_KEY_ID={{ .s3_access_key | toJSON }}
AWS_SECRET_ACCESS_KEY={{ .s3_secret_key | toJSON }}
{{ end }}
        EOF
      }

      env {
        PENPOT_PUBLIC_URI                 = "https://penpot.2kb.zip"
        PENPOT_DATABASE_USERNAME          = "penpot"
        PENPOT_REDIS_URI                  = "redis://100.96.114.116:6379/0"
        PENPOT_OBJECTS_STORAGE_BACKEND    = "s3"
        PENPOT_OBJECTS_STORAGE_S3_REGION  = "us-east-1"
        PENPOT_OBJECTS_STORAGE_S3_BUCKET  = "penpot"
        PENPOT_OBJECTS_STORAGE_S3_ENDPOINT = "http://100.100.1.51:9000" #TODO consul names everywhere
        PENPOT_OIDC_BASE_URI              = "https://id.2kb.zip"
        PENPOT_SSRF_ALLOWED_HOSTS         = "id.2kb.zip 100.100.1.51"
        PENPOT_FLAGS                      = "disable-registration enable-login-with-oidc enable-oidc-registration disable-login-with-password disable-email-verification enable-log-invitation-tokens enable-access-tokens disable-onboarding disable-google-fonts-provider enable-mcp disable-admin-console"
        PENPOT_OIDC_NAME                  = "Pocket ID"
        TZ                                = "Europe/Stockholm"
      }

      resources {
        cpu        = 2000
        memory     = 2048
        memory_max = 4096
      }
    }

    task "exporter" {
      logs {
        max_files     = 5
        max_file_size = 20
      }
      shutdown_delay = "10s"
      kill_timeout   = "30s"
      driver         = "docker"

      config {
        image = "penpotapp/exporter:2.20.0@sha256:7a7374a251c9401371aa720c28ab5e150a94ad0a00201eeda53b012864459af2"
        ports = ["exporter"]
      }

      template {
        destination = "secrets/exporter.env"
        env         = true
        change_mode = "restart"
        perms       = "0600"
        data        = <<-EOF
{{ with nomadVar "nomad/jobs/penpot" }}
PENPOT_SECRET_KEY={{ .secret_key | toJSON }}
{{ end }}
        EOF
      }

      env {
        PENPOT_PUBLIC_URI = "https://penpot.2kb.zip"
        # Render through the local frontend instead of the public URL (home -> cloud -> home hop).
        PENPOT_INTERNAL_URI = "http://127.0.0.1:8080"
        PENPOT_REDIS_URI  = "redis://100.96.114.116:6379/0" #TODO consul name
        TZ                = "Europe/Stockholm"
      }

      resources {
        cpu        = 1500
        memory     = 1024
        memory_max = 4096
      }
    }
  }
}
