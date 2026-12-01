job "notesx" {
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

  group "notesx" {
    count = 1

    network {
      mode = "bridge"

      port "http" {
        host_network = "tailscale"
        to           = 3000
      }
    }

    volume "db" {
      type      = "host"
      read_only = false
      source    = "notesx_db"
    }

    volume "userfiles" {
      type      = "host"
      read_only = false
      source    = "notesx_userfiles"
    }

    task "server" {
      shutdown_delay = "10s"
      kill_timeout   = "30s"
      driver         = "docker"

      config {
        image   = "ghcr.io/note-sx/server:1.2.1@sha256:1f1083c33d97abcba69764bbf61d043bbb43d4566a8b420644e0a164291e3a25"
        ports   = ["http"]
        command = "sh"
        args = [
          "-c",
          "cp /local/note.html /notesx/app/src/v1/templates/note.html && exec node dist/index.js",
        ]
      }

      volume_mount {
        volume      = "db"
        destination = "/notesx/db"
        read_only   = false
      }

      volume_mount {
        volume      = "userfiles"
        destination = "/notesx/userfiles"
        read_only   = false
      }

      template {
        destination = "local/note.html"
        change_mode = "restart"
        data        = <<-HTML
<!DOCTYPE HTML>
<html TEMPLATE_HTML>
<head>
    <meta charset='utf-8'>
    <meta name='viewport' content='width=device-width, initial-scale=1'>
    <title>TEMPLATE_TITLE</title>
    TEMPLATE_OG_TITLE
    TEMPLATE_META_DESCRIPTION
    <link rel='icon' type='image/x-icon' href='/favicon.ico'>
    <style>
        TEMPLATE_WIDTH
    </style>
    <link rel='stylesheet' href='TEMPLATE_CSS'>
    <link rel='stylesheet' href='TEMPLATE_ASSETS_WEBROOT/global-note-styles.css'>
    <script src='TEMPLATE_ASSETS_WEBROOT/app.js'></script>
    TEMPLATE_SCRIPTS
</head>
<body TEMPLATE_BODY>
<div class='app-container'>
    <div class='horizontal-main-container'>
        <div class='workspace'>
            <div class='workspace-split mod-vertical mod-root'>
                <div class='workspace-leaf mod-active'>
                    <div class='workspace-leaf-content'>
                        <div class='view-content'>
                            <div class='markdown-reading-view' style='height:100%;width:100%;'>
                                <div TEMPLATE_PREVIEW>
                                    <div class='markdown-preview-sizer markdown-preview-section'>
                                        <div TEMPLATE_PUSHER></div>
                                        TEMPLATE_NOTE_CONTENT
                                    </div>
                                </div>
                            </div>
                        </div>
                    </div>
                </div>
            </div>
        </div>
    </div>
    <div class='status-bar' style='display:flex !important;position:fixed !important;'>
        <div class='status-bar-item'>
            <span id='theme-mode-toggle' class='status-bar-item-segment'>🌓</span>
        </div>
    </div>
</div>
TEMPLATE_ENCRYPTED_DATA
TEMPLATE_DECRYPTION_FUNCTIONS
</body>
</html>
HTML
      }

      template {
        destination = "secrets/app.env"
        env         = true
        change_mode = "restart"
        perms       = "0600"
        data        = <<-EOF
{{ with nomadVar "nomad/jobs/notesx" }}
HASH_SALT={{ .hash_salt | toJSON }}
{{ end }}
EOF
      }

      env {
        TZ                     = "Europe/Stockholm"
        BASE_WEB_URL           = "https://notes.2kb.zip"
        FOLDER_PREFIX          = "2"
        MAXIMUM_UPLOAD_SIZE_MB = "150"

        ALLOW_NEW_USERS = "false"
      }

      resources {
        cpu        = 100
        memory     = 128
        memory_max = 256
      }

      service {
        name     = "notesx"
        port     = "http"
        provider = "nomad"
        tags = [
          "traefik.enable=true",
          "traefik.http.routers.notesx.rule=Host(`notes.2kb.zip`)",
          "traefik.http.routers.notesx.entrypoints=websecure",
          "traefik.http.routers.notesx.tls=true",

          "traefik.http.routers.notesx-note.rule=Host(`notes.2kb.zip`) && PathRegexp(`^/[a-z0-9]{8}$`)",
          "traefik.http.routers.notesx-note.entrypoints=websecure",
          "traefik.http.routers.notesx-note.tls=true",
          "traefik.http.routers.notesx-note.priority=100",
          "traefik.http.routers.notesx-note.service=notesx",
          "traefik.http.routers.notesx-note.middlewares=tinyauth@consulcatalog",
        ]

        check {
          name     = "notesx-http"
          type     = "http"
          path     = "/v1/ping"
          interval = "30s"
          timeout  = "5s"
        }
      }

      logs {
        max_files     = 5
        max_file_size = 20
      }
    }
  }
}
