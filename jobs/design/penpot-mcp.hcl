job "penpot-mcp" {
  namespace = "default"
  update {
    max_parallel = 1
    canary       = 0
    auto_revert  = true
  }
  datacenters = ["dc1"]
  type        = "service"

  constraint {
    attribute = "${node.unique.name}"
    operator  = "="
    value     = "macbook16"
  }

  group "penpot-mcp" {
    count          = 1
    shutdown_delay = "10s"

    disconnect {
      lost_after = "1h"
    }

    network {
      mode = "bridge"

      port "http" {
        host_network = "tailscale"
        static       = 4401
        to           = 4401
      }

      port "ws" {
        host_network = "tailscale"
        static       = 4402
        to           = 4402
      }
    }

    task "penpot-mcp" {
      logs {
        max_files     = 5
        max_file_size = 20
      }
      shutdown_delay = "10s"
      kill_timeout   = "30s"
      driver         = "docker"

      config {
        image   = "registry.private.2kb.zip/penpot-mcp:2.18.5@sha256:2046d9330905a54af600f21e4e9e2ac73c21b06d7c9a71eee470300a8b4b220f"
        ports   = ["http", "ws"]
        command = "node"
        args    = ["/app/mcp/packages/server/dist/index.js", "--multi-user"]
      }

      env {
        PENPOT_MCP_SERVER_HOST    = "0.0.0.0"
        PENPOT_MCP_SERVER_PORT    = "4401"
        PENPOT_MCP_WEBSOCKET_PORT = "4402"
        PENPOT_MCP_REMOTE_MODE    = "true"
        PENPOT_MCP_LOG_LEVEL      = "info"
        TZ                        = "Europe/Stockholm"
      }

      resources {
        cpu        = 1000
        memory     = 512
        memory_max = 1536
      }
    }
  }
}
