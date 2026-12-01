job "strata-reservation" {
  namespace   = "default"
  datacenters = ["dc1"]
  type        = "service"

  constraint {
    attribute = "${node.unique.id}"
    value     = "9159bdea-3df5-c609-7ef4-4bec9056cb91"
  }

  meta {
    ownership = "External systemd service; this job observes and reserves only"
    unit      = "strata-gyro-m-abliterated.service"
  }

  group "observer" {
    count = 1

    network {
      mode = "host"
      port "inference" {
        host_network = "tailscale"
        static       = 18089
      }
      port "metrics" {
        host_network = "tailscale"
      }
    }

    task "observer" {
      driver         = "raw_exec"
      user           = "rekk"
      kill_timeout   = "5s"
      shutdown_delay = "5s"

      config {
        command = "/usr/bin/python3"
        args    = ["-u", "${NOMAD_TASK_DIR}/observer.py"]
      }

      template {
        destination = "local/observer.py"
        perms       = "0644"
        change_mode = "restart"
        data        = file("scripts/strata-observer.py")
      }

      template {
        destination = "secrets/strata.env"
        env         = true
        perms       = "0600"
        change_mode = "restart"
        data        = <<-EOF
{{ with nomadVar "nomad/jobs/strata-reservation" }}
STRATA_API_KEY={{ .strata_api_key | toJSON }}
{{ end }}
EOF
      }

      # Scheduler bookkeeping for the external model. Actual load is exported
      # from its systemd cgroup; Nomad task charts measure only this observer.
      resources {
        cpu        = 40000
        memory     = 49152
        memory_max = 57344
      }

      service {
        name     = "strata-gyro-m-abliterated"
        port     = "inference"
        provider = "consul"
        tags     = ["external-systemd", "one-slot", "cpu-vision"]
        check {
          name     = "external-strata-loaded"
          type     = "http"
          port     = "metrics"
          path     = "/health"
          interval = "15s"
          timeout  = "3s"
        }
      }

      service {
        name     = "strata-observer"
        port     = "metrics"
        provider = "consul"
        tags     = ["metrics", "external-systemd"]
        check {
          type     = "http"
          path     = "/health"
          interval = "15s"
          timeout  = "3s"
        }
      }

      logs {
        max_files     = 2
        max_file_size = 5
      }
    }
  }
}
