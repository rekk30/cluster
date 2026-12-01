job "plex" {
  namespace = "default"
  update {
    max_parallel = 1
    canary       = 0
    auto_revert  = false
  }
  datacenters = ["dc1"]
  type        = "service"

  group "plex" {
    count = 1

    volume "plex_config" {
      type      = "host"
      read_only = false
      source    = "plex_config"
    }
    volume "torrents_complete" {
      type      = "host"
      read_only = false
      source    = "torrents_complete"
    }
    volume "torrents_incomplete" {
      type      = "host"
      read_only = false
      source    = "torrents_incomplete"
    }

    network {
      port "http" {
        static       = 32400
        host_network = "tailscale"
      }
    }

    task "plex" {
      logs {
        max_files     = 3
        max_file_size = 5
      }
      shutdown_delay = "10s"
      kill_timeout   = "30s"
      driver         = "docker"

      volume_mount {
        volume      = "plex_config"
        destination = "/config"
        read_only   = false
      }
      volume_mount {
        volume      = "torrents_complete"
        destination = "/data"
        read_only   = false
      }
      volume_mount {
        volume      = "torrents_incomplete"
        destination = "/transcode"
        read_only   = false
      }

      config {
        image        = "plexinc/pms-docker:1.43.1.10611-1e34174b1@sha256:8b5bcdf7b506fe051aa1a0a0d464efdb3ad8c0fb1f8a4dfb27a8c489b609920c"
        runtime      = "nvidia"
        ports        = ["http"]
        network_mode = "host"
        security_opt = [
          "no-new-privileges:false",
          "apparmor=unconfined",
          "seccomp=unconfined",
        ]
        cap_add = ["SETGID", "SETUID", "CHOWN", "DAC_OVERRIDE", "FOWNER"]
      }

      template {
        destination = "secrets/app.env"
        env         = true
        change_mode = "restart"
        perms       = "0600"
        data        = <<-EOF
{{ with nomadVar "nomad/jobs/plex" }}
PLEX_CLAIM={{ .plex_claim | toJSON }}
{{ end }}
EOF
      }

      env {
        TZ = "Europe/Stockholm"

        NVIDIA_VISIBLE_DEVICES     = "GPU-9f1d259d-ff53-56dc-72fa-292b8a1262c9"
        NVIDIA_DRIVER_CAPABILITIES = "compute,video,utility"

        ADVERTISE_IP = "https://plex.private.2kb.zip,https://100-100-2-2.83d3e72ff3924585993a5321dd248902.plex.direct:32400,https://192-168-1-55.83d3e72ff3924585993a5321dd248902.plex.direct:32400"

        PLEX_UID = "1000"
        PLEX_GID = "1000"
      }

      resources {
        cpu        = 4000
        memory     = 512
        memory_max = 4096
      }

      service {
        name = "plex"
        port = "http"
        tags = [
          "traefik.enable=true",
          "traefik.http.routers.plex.rule=Host(`plex.private.2kb.zip`)",
          "traefik.http.services.plex.loadbalancer.server.port=32400",
          "traefik.http.routers.plex.entrypoints=websecure-private",
          "traefik.http.routers.plex.tls=true",
        ]

        check {
          name     = "plex-http"
          type     = "http"
          path     = "/identity"
          interval = "15s"
          timeout  = "5s"
        }
      }
    }
  }
}
