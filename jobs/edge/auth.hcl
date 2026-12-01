job "auth" {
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

  group "auth" {
    count = 1

    volume "pocketid_data" {
      type      = "host"
      read_only = false
      source    = "pocketid_data"
    }

    volume "tinyauth_data" {
      type      = "host"
      read_only = false
      source    = "tinyauth_data"
    }

    network {
      port "pocketid" {
        host_network = "tailscale"
        static       = 1411
        to           = 1411
      }

      port "tinyauth" {
        host_network = "tailscale"
        static       = 3010
        to           = 3010
      }
    }

    task "pocketid" {
      logs {
        max_files     = 3
        max_file_size = 5
      }
      shutdown_delay = "10s"
      kill_timeout   = "30s"
      driver         = "docker"

      config {
        dns_servers = ["100.100.1.51", "100.100.1.52"]
        image       = "ghcr.io/pocket-id/pocket-id:v2@sha256:4a277d141d6069fd9a7b321a9aca80f4b9812b8fa122ee566d2f15900e3d8448"
        ports       = ["pocketid"]
      }

      volume_mount {
        volume      = "pocketid_data"
        destination = "/app/data"
        read_only   = false
      }

      template {
        destination = "secrets/app.env"
        env         = true
        change_mode = "restart"
        perms       = "0600"
        data        = <<-EOF
{{ with nomadVar "nomad/jobs/auth" }}
ENCRYPTION_KEY={{ .encryption_key | toJSON }}
{{ end }}
EOF
      }

      env {
        TZ = "Europe/Stockholm"

        APP_URL     = "https://id.2kb.zip"
        TRUST_PROXY = "true"
        PUID        = "0"
        PGID        = "0"

        ANALYTICS_DISABLED = "true"
      }

      resources {
        cpu        = 100
        memory     = 192
        memory_max = 256
      }

      service {
        name     = "pocketid"
        port     = "pocketid"
        provider = "consul"
        tags = [
          "traefik.enable=true",
          "traefik.http.routers.pocketid.rule=Host(`id.2kb.zip`)",
          "traefik.http.routers.pocketid.entrypoints=websecure",
          "traefik.http.routers.pocketid.tls=true",
          "traefik.http.services.pocketid.loadbalancer.server.port=1411",
        ]

        check {
          name     = "pocketid-tcp"
          type     = "tcp"
          interval = "15s"
          timeout  = "3s"
        }
      }
    }

    task "tinyauth" {
      logs {
        max_files     = 3
        max_file_size = 5
      }
      shutdown_delay = "10s"
      kill_timeout   = "30s"
      driver         = "docker"

      config {
        dns_servers = ["100.100.1.51", "100.100.1.52"]
        image       = "ghcr.io/tinyauthapp/tinyauth:v5.2.0@sha256:220aa235c76393a73fece831d7ba967b8698d3907fd8e3c4c952f699c7b142a5"
        ports       = ["tinyauth"]
      }

      volume_mount {
        volume      = "tinyauth_data"
        destination = "/data"
        read_only   = false
      }

      template {
        destination = "secrets/app.env"
        env         = true
        change_mode = "restart"
        perms       = "0600"
        data        = <<-EOF
{{ with nomadVar "nomad/jobs/auth" }}
TINYAUTH_OAUTH_PROVIDERS_GITHUB_CLIENTID={{ .tinyauth_oauth_providers_github_clientid | toJSON }}
TINYAUTH_OAUTH_PROVIDERS_GITHUB_CLIENTSECRET={{ .tinyauth_oauth_providers_github_clientsecret | toJSON }}
TINYAUTH_OAUTH_PROVIDERS_GOOGLE_CLIENTID={{ .tinyauth_oauth_providers_google_clientid | toJSON }}
TINYAUTH_OAUTH_PROVIDERS_GOOGLE_CLIENTSECRET={{ .tinyauth_oauth_providers_google_clientsecret | toJSON }}
TINYAUTH_OAUTH_PROVIDERS_POCKETID_CLIENTID={{ .tinyauth_oauth_providers_pocketid_clientid | toJSON }}
TINYAUTH_OAUTH_PROVIDERS_POCKETID_CLIENTSECRET={{ .tinyauth_oauth_providers_pocketid_clientsecret | toJSON }}
{{ end }}
EOF
      }

      # OAuth whitelists stay out of plaintext config; values are scoped Variables.
      template {
        destination = "secrets/acl.env"
        env         = true
        change_mode = "restart"
        perms       = "0600"
        data        = <<-EOF
{{ with nomadVar "nomad/jobs/auth" }}
TINYAUTH_OAUTH_WHITELIST={{ .tinyauth_home_emails | toJSON }}
TINYAUTH_APPS_NOMAD_OAUTH_WHITELIST={{ .tinyauth_admin_emails | toJSON }}
TINYAUTH_APPS_CONSUL_OAUTH_WHITELIST={{ .tinyauth_admin_emails | toJSON }}
TINYAUTH_APPS_TRAEFIK_OAUTH_WHITELIST={{ .tinyauth_admin_emails | toJSON }}
TINYAUTH_APPS_MARIMO_OAUTH_WHITELIST={{ .tinyauth_admin_emails | toJSON }}
TINYAUTH_APPS_TUTOR_OAUTH_WHITELIST={{ .tinyauth_admin_emails | toJSON }}
TINYAUTH_APPS_QBITTORRENT_OAUTH_WHITELIST={{ .tinyauth_home_emails | toJSON }}
TINYAUTH_APPS_DOWNLOADS_OAUTH_WHITELIST={{ .tinyauth_home_emails | toJSON }}
TINYAUTH_APPS_GLANCE_OAUTH_WHITELIST={{ .tinyauth_home_emails | toJSON }}
TINYAUTH_APPS_NOTESX_OAUTH_WHITELIST={{ .tinyauth_home_emails | toJSON }}
TINYAUTH_APPS_HERMESUI_OAUTH_WHITELIST={{ .tinyauth_home_emails | toJSON }}
TINYAUTH_APPS_HERMESWEBUI_OAUTH_WHITELIST={{ .tinyauth_home_emails | toJSON }}
TINYAUTH_APPS_OPENWEBUI_OAUTH_WHITELIST={{ .tinyauth_home_emails | toJSON }}
TINYAUTH_APPS_DBX_OAUTH_WHITELIST={{ .tinyauth_home_emails | toJSON }}
TINYAUTH_APPS_CHARTDB_OAUTH_WHITELIST={{ .tinyauth_home_emails | toJSON }}
{{ end }}
EOF
      }

      env {
        TZ = "Europe/Stockholm"

        TINYAUTH_APPURL             = "https://auth.2kb.zip"
        TINYAUTH_SERVER_PORT        = "3010"
        TINYAUTH_DATABASE_PATH      = "/data/tinyauth.db"
        TINYAUTH_RESOURCES_PATH     = "/data/resources"
        TINYAUTH_UI_BACKGROUNDIMAGE = "/resources/wallpaper.jpg"

        TINYAUTH_AUTH_SECURECOOKIE   = "true"
        TINYAUTH_AUTH_TRUSTEDPROXIES = "127.0.0.1/32,100.64.0.0/10,172.16.0.0/12"

        TINYAUTH_APPS_NOMAD_CONFIG_DOMAIN     = "nomad.private.2kb.zip"
        TINYAUTH_APPS_CONSUL_CONFIG_DOMAIN    = "consul.private.2kb.zip"
        TINYAUTH_APPS_TRAEFIK_CONFIG_DOMAIN   = "traefik.private.2kb.zip"

        TINYAUTH_APPS_MARIMO_CONFIG_DOMAIN   = "notebook.private.2kb.zip"
        TINYAUTH_APPS_TUTOR_CONFIG_DOMAIN    = "tutor.private.2kb.zip"

        TINYAUTH_APPS_QBITTORRENT_CONFIG_DOMAIN   = "torrent.private.2kb.zip"
        TINYAUTH_APPS_DOWNLOADS_CONFIG_DOMAIN     = "downloads.private.2kb.zip"
        TINYAUTH_APPS_GLANCE_CONFIG_DOMAIN        = "2kb.zip"
        TINYAUTH_APPS_NOTESX_CONFIG_DOMAIN        = "notes.2kb.zip"
        TINYAUTH_APPS_HERMESUI_CONFIG_DOMAIN      = "hermes-ui.private.2kb.zip"
        TINYAUTH_APPS_HERMESWEBUI_CONFIG_DOMAIN   = "hermes-webui.private.2kb.zip"
        TINYAUTH_APPS_OPENWEBUI_CONFIG_DOMAIN     = "open-webui.private.2kb.zip"
        TINYAUTH_APPS_DBX_CONFIG_DOMAIN           = "dbx.2kb.zip"
        TINYAUTH_APPS_CHARTDB_CONFIG_DOMAIN       = "chartdb.2kb.zip"

        # GitHub OAuth callback: https://auth.2kb.zip/api/oauth/callback/github
        # Google OAuth callback: https://auth.2kb.zip/api/oauth/callback/google
        # PocketID OIDC callback: https://auth.2kb.zip/api/oauth/callback/pocketid
        TINYAUTH_OAUTH_PROVIDERS_POCKETID_AUTHURL     = "https://id.2kb.zip/authorize"
        TINYAUTH_OAUTH_PROVIDERS_POCKETID_TOKENURL    = "https://id.2kb.zip/api/oidc/token"
        TINYAUTH_OAUTH_PROVIDERS_POCKETID_USERINFOURL = "https://id.2kb.zip/api/oidc/userinfo"
        TINYAUTH_OAUTH_PROVIDERS_POCKETID_REDIRECTURL = "https://auth.2kb.zip/api/oauth/callback/pocketid"
        TINYAUTH_OAUTH_PROVIDERS_POCKETID_SCOPES      = "openid email profile groups"
        TINYAUTH_OAUTH_PROVIDERS_POCKETID_NAME        = "Pocket ID"

        # v5.2 explicit claim mapping; app ACLs use email whitelists because
        # Google provides no groups claim.
        TINYAUTH_OAUTH_PROVIDERS_GOOGLE_CLAIMS_USERNAME = "email"
        TINYAUTH_OAUTH_PROVIDERS_GOOGLE_CLAIMS_EMAIL    = "email"
        TINYAUTH_OAUTH_PROVIDERS_GOOGLE_CLAIMS_NAME     = "name"
      }

      resources {
        cpu        = 100
        memory     = 64
        memory_max = 256
      }

      service {
        name     = "tinyauth"
        port     = "tinyauth"
        provider = "consul"
        tags = [
          "traefik.enable=true",

          "traefik.http.routers.tinyauth.rule=Host(`auth.2kb.zip`)",
          "traefik.http.routers.tinyauth.entrypoints=websecure",
          "traefik.http.routers.tinyauth.tls=true",
          "traefik.http.services.tinyauth.loadbalancer.server.port=3010",

          "traefik.http.middlewares.tinyauth.forwardauth.address=http://tinyauth.service.consul:3010/api/auth/traefik",
          "traefik.http.middlewares.tinyauth.forwardauth.trustForwardHeader=true",
          "traefik.http.middlewares.tinyauth.forwardauth.authResponseHeaders=remote-user,remote-email,remote-name,remote-groups,remote-sub",
        ]

        check {
          name     = "tinyauth-tcp"
          type     = "tcp"
          interval = "15s"
          timeout  = "3s"
        }
      }
    }
  }
}
