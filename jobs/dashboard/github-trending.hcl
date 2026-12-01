job "github-trending" {
  datacenters = ["dc1"]
  namespace   = "default"
  type        = "service"
  update {
    max_parallel = 1
    canary       = 0
    auto_revert  = true
  }

  constraint {
    attribute = "${meta.provider}"
    value     = "hostinger"
  }

  group "github-trending" {
    network {
      port "http" {
        static       = 8091
        host_network = "tailscale"
      }
    }

    volume "glance_config" {
      type      = "host"
      source    = "glance_config"
      read_only = true
    }

    task "github-trending" {
      driver       = "docker"
      kill_signal  = "SIGTERM"
      kill_timeout = "30s"

      config {
        image   = "python:3.13-alpine@sha256:540c7d91f98ff6880174c40e99067bf5941eb54d818a7a5e094d188b196a934d"
        command = "python"
        args    = ["/app/config/github-trending.py"]
        ports   = ["http"]
      }

      volume_mount {
        volume      = "glance_config"
        destination = "/app/config"
        read_only   = true
      }

      resources {
        cpu        = 50
        memory     = 64
        memory_max = 128
      }

      logs {
        max_files     = 3
        max_file_size = 5
      }
    }
  }
}
