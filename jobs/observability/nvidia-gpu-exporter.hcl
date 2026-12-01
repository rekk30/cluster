job "nvidia-gpu-exporter" {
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

  group "nvidia-gpu-exporter" {
    count = 1

    network {
      port "metrics" {
        host_network = "tailscale"
        static       = 9400
      }
    }

    task "dcgm-exporter" {
      logs {
        max_files     = 3
        max_file_size = 5
      }
      shutdown_delay = "10s"
      kill_timeout   = "30s"
      driver         = "docker"

      config {
        image        = "nvcr.io/nvidia/k8s/dcgm-exporter:4.5.3-4.8.2-distroless@sha256:60d3b00ac80b4ae77f94dae2f943685605585ad9e92fdccda3154d009ae317cc"
        network_mode = "host"
        runtime      = "nvidia"
      }

      env {
        NVIDIA_VISIBLE_DEVICES = "all"
      }

      resources {
        cpu        = 100
        memory     = 768
        memory_max = 2048
      }

      service {
        name     = "nvidia-gpu-exporter"
        port     = "metrics"
        provider = "consul"
        tags     = ["metrics", "gpu", "gpu_vendor=nvidia"]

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
