job "alloy-system" {
  namespace = "default"
  update {
    max_parallel = 1
  }
  datacenters = ["dc1"]
  type        = "system"

  group "alloy" {
    volume "nomad_logs" {
      type      = "host"
      source    = "nomad_logs"
      read_only = true
    }

    volume "alloy_data" {
      type      = "host"
      source    = "alloy_data"
      read_only = false
    }

    network {
      port "http" {
        host_network = "tailscale"
        static       = 12345
      }
    }

    task "alloy" {
      logs {
        max_files     = 3
        max_file_size = 5
      }
      shutdown_delay = "10s"
      kill_timeout   = "30s"
      driver         = "docker"

      env {
        CLUSTER_NAME    = "homelab"
        NOMAD_NODE_NAME = "${node.unique.name}"
        NODE_CLASS      = "${meta.class}"
        PROVIDER        = "${meta.provider}"
        NODE_ARCH       = "${attr.cpu.arch}"
        NOMAD_HTTP_ADDR = "${attr.unique.network.ip-address}:4646"
      }

      config {
        dns_servers = ["100.100.1.51", "100.100.1.52"]
        # cAdvisor requires privileged mode and host mounts; HTTP is Tailscale-only.
        image           = "grafana/alloy:v1.19.2@sha256:b8ec653c44235fbe910879145dac3597d66b0aaecf60bcbbe82580767771a839"
        force_pull      = false
        network_mode    = "host"
        cgroupns        = "host"
        privileged      = true
        readonly_rootfs = true
        security_opt    = ["no-new-privileges:true"]
        args = [
          "run",
          "--server.http.listen-addr=${attr.unique.network.ip-address}:12345",
          "--storage.path=/var/lib/alloy/data",
          "/local/alloy.river",
        ]
        volumes = [
          "/:/rootfs:ro",
          "/proc:/host/proc:ro",
          "/sys:/host/sys:ro",
          "/dev/disk:/dev/disk:ro",
          "/var/run:/var/run:ro",
          "/var/run/docker.sock:/var/run/docker.sock:ro",
          "/var/lib/docker:/var/lib/docker:ro",
          "/var/log:/var/log:ro",
          "/run/log/journal:/run/log/journal:ro",
          "/var/lib/systemd:/var/lib/systemd:ro",
          "/etc/machine-id:/etc/machine-id:ro",
        ]
      }

      volume_mount {
        volume      = "nomad_logs"
        destination = "/opt/nomad/alloc"
        read_only   = true
      }

      volume_mount {
        volume      = "alloy_data"
        destination = "/var/lib/alloy"
        read_only   = false
      }

      template {
        destination = "secrets/control-plane.env"
        env         = true
        perms       = "0600"
        data        = <<-EOF
SEARXNG_METRICS_PASSWORD={{ with nomadVar "nomad/jobs/alloy-system" }}{{ .searxng_metrics_password | toJSON }}{{ end }}
LITELLM_METRICS_TOKEN={{ with nomadVar "nomad/jobs/alloy-system" }}{{ .litellm_metrics_token | toJSON }}{{ end }}
NOMAD_MONITOR_TOKEN={{ with nomadVar "nomad/jobs/alloy-system" }}{{ .nomad_monitor_token | toJSON }}{{ end }}
CONSUL_MONITOR_TOKEN={{ with nomadVar "nomad/jobs/alloy-system" }}{{ .consul_monitor_token | toJSON }}{{ end }}
EOF
      }

      template {
        destination   = "local/alloy.river"
        change_mode   = "signal"
        change_signal = "SIGHUP"
        data          = file("config/observability/alloy/alloy.river")
      }

      resources {
        cpu        = 300
        memory     = 512
        memory_max = 512
      }

      service {
        name     = "alloy"
        port     = "http"
        provider = "consul"
        tags     = ["metrics"]

        check {
          type     = "http"
          path     = "/-/ready"
          interval = "10s"
          timeout  = "2s"
        }
      }
    }
  }
}
