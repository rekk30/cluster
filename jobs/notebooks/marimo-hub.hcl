# Recipes live in ~/projects/marimo-cluster (MARIMO_DIR); this repo only pins deployed digests.
variable "hub_image" {
  type    = string
  default = "ghcr.io/marimo-team/marimohub:0.4.16@sha256:8806f7313d5f4acd36244929e18d9964bdf22b140167e3da4476063dd4776975"
}
variable "analysis_image" {
  type    = string
  default = "registry.private.2kb.zip/marimo-analysis@sha256:36db4ed0e3b74875578df2d9e537f133aa419a463a66046b2a626dd81ef340ff"
}
variable "gpu_image" {
  type    = string
  default = "registry.private.2kb.zip/marimo-gpu@sha256:fa753fd978cc29a80f81e2d40a22b0ad47de05355859b3093e295628abdb6986"
}

job "marimo-hub" {
  datacenters = ["dc1"]
  type        = "service"
  constraint {
    attribute = "${node.unique.name}"
    value     = "rekkserver"
  }
  group "hub" {
    count = 1
    update {
      max_parallel = 1
      auto_revert  = true
    }
    volume "state" {
      type      = "host"
      source    = "marimohub_runtime"
      read_only = false
    }
    volume "docker" {
      type      = "host"
      source    = "docker_sock"
      read_only = false
    }
    network {
      mode = "host"
      port "http" {
        static       = 18100
        host_network = "tailscale"
      }
      port "hub" {
        static       = 18101
        host_network = "tailscale"
      }
    }
    task "hub" {
      driver       = "docker"
      kill_timeout = "60s"
      config {
        image        = var.hub_image
        force_pull   = false
        network_mode = "host"
        # Upstream image ships no docker CLI; compute backend shells out to it.
        # shortcut: host CLI bind mount, replace with a derived image on next rebuild.
        mounts = [
          {
            type     = "bind"
            source   = "/usr/bin/docker"
            target   = "/usr/local/bin/docker"
            readonly = true
          }
        ]
      }
      volume_mount {
        volume      = "state"
        destination = "/var/lib/cluster/marimo-hub"
      }
      volume_mount {
        volume      = "docker"
        destination = "/var/run/docker.sock"
      }
      env {
        PORT                                        = "18101"
        MARIMOHUB_BIND_HOST                         = "127.0.0.1"
        MARIMOHUB_APP_BASE_URL                      = "https://notebook.private.2kb.zip"
        MARIMOHUB_THEME_NAME                        = "Rekk Notebook Lab"
        MARIMOHUB_STORAGE_BACKEND                   = "fs"
        MARIMOHUB_STORAGE_FS_ROOT                   = "/var/lib/cluster/marimo-hub/storage"
        MARIMOHUB_COMPUTE_BACKEND                   = "docker"
        MARIMOHUB_COMPUTE_IMAGE                     = "${var.analysis_image},${var.gpu_image}"
        MARIMOHUB_COMPUTE_DOCKER_HOST               = "127.0.0.1"
        MARIMOHUB_COMPUTE_DOCKER_BIND_HOST          = "127.0.0.1"
        MARIMOHUB_COMPUTE_DOCKER_NETWORK            = "cluster-marimo"
        MARIMOHUB_COMPUTE_DOCKER_OWNER_TAG          = "cluster-marimo"
        MARIMOHUB_COMPUTE_PROFILES                  = "analysis:cpu=2;mem=2Gi,model:cpu=4;mem=6Gi"
        MARIMOHUB_COMPUTE_PROFILE_OVERRIDE          = "editors"
        MARIMOHUB_SANDBOX_EXPOSURE                  = "proxy"
        MARIMOHUB_SANDBOX_PROXY_ACK_UNTRUSTED       = "true"
        MARIMOHUB_SANDBOX_AUTH                      = "on"
        MARIMOHUB_AUTH_BACKEND                      = "proxy-header"
        MARIMOHUB_AUTH_PROXY_HEADER                 = "Remote-Email,Remote-User"
        MARIMOHUB_AUTH_ALLOWED_EMAIL_DOMAINS        = "gmail.com"
        MARIMOHUB_DEFAULT_ROLE                      = "none"
        MARIMOHUB_PROJECT_CREATION                  = "restricted"
        MARIMOHUB_EDITOR_SANDBOX_SHARING            = "exclusive"
        MARIMOHUB_PERSIST_WORKSPACE                 = "workspace"
        MARIMOHUB_RUN_MAINTENANCE                   = "true"
        MARIMOHUB_MAX_SESSIONS_PER_USER             = "2"
        MARIMOHUB_MAX_APPS_PER_PROJECT              = "1"
        MARIMOHUB_SESSION_IDLE_TIMEOUT_SECONDS      = "43200"
        MARIMOHUB_SESSION_MAX_LIFETIME_SECONDS      = "43200"
        MARIMOHUB_SESSION_SNAPSHOT_INTERVAL_SECONDS = "60"
        MARIMOHUB_SANDBOX_STARTUP_TIMEOUT_SECONDS   = "600"
        MARIMOHUB_AI_BACKEND                        = "openai-compatible"
        MARIMOHUB_AI_UPSTREAM_BASE_URL              = "https://litellm.private.2kb.zip/v1"
        MARIMOHUB_AI_MODEL                          = "strata-iq3-xxs"
        MARIMOHUB_AI_ALLOWED_MODELS                 = "strata-iq3-xxs"
        MARIMOHUB_AI_MAX_TOKENS                     = "4096"
        MARIMOHUB_AI_TOKEN_TTL_SECONDS              = "14400"
        MARIMOHUB_AI_RULES                          = "Explain calculations step by step. Use notebook variables and verified data. Label synthetic examples. Do not load large models or start GPU work without an explicit request."
      }
      template {
        destination = "secrets/app.env"
        env         = true
        change_mode = "restart"
        perms       = "0600"
        data        = <<-EOF
{{ with nomadVar "nomad/jobs/marimo-hub" }}
MARIMOHUB_AUTH_SESSION_SECRET={{ .session_secret | toJSON }}
MARIMOHUB_AI_UPSTREAM_API_KEY={{ .litellm_api_key | toJSON }}
MARIMOHUB_SUPER_ADMINS={{ .owner_email | toJSON }}
{{ end }}
EOF
      }
      # Explicit oversubscription: kernels have separate 6 GiB aggregate admission.
      resources {
        cpu        = 500
        memory     = 64
        memory_max = 1024
      }
    }
    task "gateway" {
      driver         = "docker"
      shutdown_delay = "5s"
      config {
        image        = "nginx:1.29-alpine@sha256:5616878291a2eed594aee8db4dade5878cf7edcb475e59193904b198d9b830de"
        network_mode = "host"
        ports        = ["http"]
        volumes      = ["local/nginx.conf:/etc/nginx/nginx.conf:ro"]
      }
      template {
        destination = "local/nginx.conf"
        data        = <<-EOF
worker_processes 1;
events { worker_connections 256; }
http {
  access_log off;
  map $http_upgrade $connection_upgrade { default upgrade; '' close; }
  map $http_remote_email $marimo_owner { default 0; "{{ with nomadVar "nomad/jobs/marimo-hub" }}{{ .owner_email }}{{ end }}" 1; }
  map $uri $marimo_identity { default $http_remote_email; ~^/api/ai/v1/ ""; }
  server {
    listen 100.100.2.2:18100;
    allow 100.100.1.51;
    deny all;
    client_max_body_size 100m;
    proxy_http_version 1.1;
    proxy_set_header Host $http_host;
    proxy_set_header X-Forwarded-Proto https;
    proxy_set_header Upgrade $http_upgrade;
    proxy_set_header Connection $connection_upgrade;
    proxy_set_header Remote-Email $marimo_identity;
    proxy_set_header Remote-User $marimo_identity;
    proxy_read_timeout 1800s;
    proxy_send_timeout 1800s;
    proxy_buffering off;
    location = /api/health {
      allow 100.100.1.51;
      allow 100.100.2.2;
      deny all;
      proxy_pass http://127.0.0.1:18101;
    }
    # Managed AI uses signed session tokens, not browser login cookies.
    location /api/ai/v1/ {
      proxy_pass http://127.0.0.1:18101;
    }
    location / {
      if ($marimo_owner = 0) { return 403; }
      proxy_pass http://127.0.0.1:18101;
    }
  }
}
EOF
      }
      resources {
        cpu        = 100
        memory     = 10
        memory_max = 128
      }
      service {
        name     = "marimo-hub"
        provider = "nomad"
        port     = "http"
        tags = [
          "traefik.enable=true",
          "traefik.http.routers.marimo.rule=Host(`notebook.private.2kb.zip`)",
          "traefik.http.routers.marimo.entrypoints=websecure-private",
          "traefik.http.routers.marimo.tls=true",
          "traefik.http.routers.marimo.middlewares=marimo-strip-identity,tinyauth@consulcatalog",
          "traefik.http.middlewares.marimo-strip-identity.headers.customrequestheaders.Remote-Email=",
          "traefik.http.middlewares.marimo-strip-identity.headers.customrequestheaders.Remote-User=",
          "traefik.http.middlewares.marimo-strip-identity.headers.customrequestheaders.Remote-Sub=",
          "traefik.http.routers.marimo-ai.rule=Host(`notebook.private.2kb.zip`) && PathPrefix(`/api/ai/v1/`)",
          "traefik.http.routers.marimo-ai.priority=100",
          "traefik.http.routers.marimo-ai.entrypoints=websecure-private",
          "traefik.http.routers.marimo-ai.tls=true",
          "traefik.http.routers.marimo-ai.middlewares=marimo-strip-identity",
        ]
        check {
          type     = "http"
          path     = "/api/health"
          interval = "15s"
          timeout  = "5s"
        }
      }
    }
  }
}
