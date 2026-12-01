job "amd-gpu-exporter" {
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
    value     = "rekkserver"
  }

  group "amd-gpu-exporter" {
    count = 1

    network {
      port "metrics" {
        host_network = "tailscale"
        static       = 5000
      }
    }

    task "amd-gpu-exporter" {
      logs {
        max_files     = 3
        max_file_size = 5
      }
      shutdown_delay = "10s"
      kill_timeout   = "30s"
      driver         = "docker"

      config {
        image        = "rocm/device-metrics-exporter:v1.5.0@sha256:73f3978ad439c24a45560ad1ee56a759ddfd213ce1f7e0e0503cf91e67205c5e"
        network_mode = "host"
        privileged   = true
        devices = [
          {
            host_path      = "/dev/kfd"
            container_path = "/dev/kfd"
          },
          {
            host_path      = "/dev/dri"
            container_path = "/dev/dri"
          },
        ]
      }

      resources {
        cpu        = 100
        memory     = 256
        memory_max = 512
      }

      service {
        name     = "amd-gpu-exporter"
        port     = "metrics"
        provider = "consul"
        tags     = ["metrics", "gpu", "gpu_vendor=amd"]

        check {
          type     = "http"
          path     = "/metrics"
          interval = "15s"
          timeout  = "5s"
        }
      }
    }
  }
}
