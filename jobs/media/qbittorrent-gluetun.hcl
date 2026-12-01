job "qbittorrent" {
  namespace = "default"
  update {
    max_parallel = 1
    canary       = 0
    auto_revert  = false
  }
  datacenters = ["dc1"]
  type        = "service"

  constraint {
    attribute = "${node.unique.name}"
    operator  = "="
    value     = "rekkserver"
  }

  group "qbt" {
    count = 1

    network {
      port "webui" {
        static       = 8080
        host_network = "tailscale"
      }
    }

    # Host volumes
    volume "qbt_config" {
      type      = "host"
      read_only = false
      source    = "qbittorrent_config"
    }
    volume "torrents" {
      type      = "host"
      read_only = false
      source    = "torrents"
    }
    # Legacy volume declaration retained for spec compatibility; no VPN task active.
    volume "gluetun" {
      type      = "host"
      read_only = false
      source    = "gluetun"
    }

    task "qbittorrent" {
      logs {
        max_files     = 3
        max_file_size = 5
      }
      shutdown_delay = "10s"
      kill_timeout   = "30s"
      driver         = "docker"

      volume_mount {
        volume      = "qbt_config"
        destination = "/config"
        read_only   = false
      }
      volume_mount {
        volume      = "torrents"
        destination = "/downloads"
        read_only   = false
      }

      config {
        image = "lscr.io/linuxserver/qbittorrent:5.1.4@sha256:c9990949e968e99333f47f49da7d16e81ba6e1469c8c46807a65b984c9e8b6ff"
        ports = ["webui"]
      }

      env {
        PUID                     = "1000"
        PGID                     = "1000"
        UMASK                    = "002"
        WEBUI_PORT               = "8080"
        QBT_CONFIRM_LEGAL_NOTICE = "1"
      }


      resources {
        cpu        = 300
        memory     = 512
        memory_max = 512
      }

      service {
        check {
          name     = "qbittorrent-ready"
          type     = "tcp"
          interval = "10s"
          timeout  = "2s"
        }
        name     = "qbittorrent"
        port     = "webui"
        provider = "nomad"
        tags = [
          "traefik.enable=true",
          "traefik.http.routers.qbt.rule=Host(`torrent.private.2kb.zip`)",
          "traefik.http.routers.qbt.entrypoints=websecure-private",
          "traefik.http.routers.qbt.tls=true",
          "traefik.http.routers.qbt.service=qbittorrent",
          "traefik.http.routers.qbt.middlewares=tinyauth@consulcatalog",
          "traefik.http.services.qbittorrent.loadbalancer.server.port=8080",
        ]
      }
    }
  }

  group "filebrowser" {
    volume "filebrowser_config" {
      type      = "host"
      source    = "filebrowser_config"
      read_only = false
    }
    volume "filebrowser_database" {
      type      = "host"
      source    = "filebrowser_database"
      read_only = false
    }
    count = 1

    network {
      port "fb" {
        static       = 8081
        host_network = "tailscale"
      }
    }

    volume "torrents_complete" {
      type      = "host"
      read_only = false
      source    = "torrents_complete"
    }

    task "filebrowser" {
      logs {
        max_files     = 3
        max_file_size = 5
      }
      shutdown_delay = "10s"
      kill_timeout   = "30s"
      driver         = "docker"

      volume_mount {
        volume      = "filebrowser_config"
        destination = "/config"
        read_only   = false
      }
      volume_mount {
        volume      = "filebrowser_database"
        destination = "/database"
        read_only   = false
      }

      volume_mount {
        volume      = "torrents_complete"
        destination = "/srv"
        read_only   = false
      }

      config {
        image = "filebrowser/filebrowser:latest@sha256:a469ea076d4a1b4b1d86a41d130f2f536cd9da996a2b1fb39c0d7635f9d89b9a"
        ports = ["fb"]
        args = [
          "--root=/srv",
          "--database=/srv/filebrowser.db",
          "--config=/local/filebrowser/settings.json",
          "--address=0.0.0.0",
          "--port=8081",
          "--noauth"
        ]
      }

      template {
        destination = "local/filebrowser/settings.json"
        change_mode = "restart"
        perms       = "0644"
        data        = file("config/filebrowser/settings.json")
      }

      resources {
        cpu        = 100
        memory     = 128
        memory_max = 256
      }

      service {
        check {
          name     = "filebrowser-ready"
          type     = "tcp"
          interval = "10s"
          timeout  = "2s"
        }
        name     = "filebrowser"
        port     = "fb"
        provider = "nomad"
        tags = [
          "traefik.enable=true",
          "traefik.http.routers.filebrowser.rule=Host(`downloads.private.2kb.zip`)",
          "traefik.http.routers.filebrowser.entrypoints=websecure-private",
          "traefik.http.routers.filebrowser.tls=true",
          "traefik.http.routers.filebrowser.service=filebrowser",
          "traefik.http.routers.filebrowser.middlewares=tinyauth@consulcatalog",
          "traefik.http.services.filebrowser.loadbalancer.server.port=8081",
        ]
      }
    }
  }
}
