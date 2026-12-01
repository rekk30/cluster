job "metamcp" {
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

  group "metamcp" {
    volume "metamcp_servers" {
      type      = "host"
      source    = "metamcp_servers"
      read_only = true
      attachment_mode = "file-system"
      access_mode     = "single-node-reader-only"
    }
    volume "metamcp_cache" {
      type      = "host"
      source    = "metamcp_cache"
      read_only = false
      attachment_mode = "file-system"
      access_mode     = "single-node-writer"
    }
    count = 1

    network {
      mode = "bridge"

      port "http" {
        host_network = "tailscale"
        static       = 12008
        to           = 12008
      }
    }

    task "metamcp" {
      template {
        destination = "secrets/cluster.env"
        env         = true
        perms       = "0600"
        data        = file("config/search/metamcp/metamcp.env.tmpl")
      }
      shutdown_delay = "10s"
      kill_timeout   = "30s"
      driver         = "docker"

      volume_mount {
        volume      = "metamcp_servers"
        destination = "/opt/mcp-servers"
        read_only   = true
      }
      volume_mount {
        volume      = "metamcp_cache"
        destination = "/home/nextjs/.cache/uv"
        read_only   = false
      }

      config {
        image   = "ghcr.io/metatool-ai/metamcp:latest@sha256:6d5e0cba4ffc4976069a980723c11042f993a978fe0f3071ba2ec8a91ebc3d41"
        command = "sh"
        args = [
          "-ec",
          "exec ./docker-entrypoint.sh",
        ]
        ports = ["http"]
      }

      resources {
        cpu        = 300
        memory     = 1536
        memory_max = 2048
      }

      service {
        name     = "metamcp"
        port     = "http"
        provider = "nomad"

        check {
          name     = "metamcp-tcp"
          type     = "tcp"
          interval = "15s"
          timeout  = "3s"
        }
      }

      logs {
        max_files     = 5
        max_file_size = 50
      }
    }
  }
}
