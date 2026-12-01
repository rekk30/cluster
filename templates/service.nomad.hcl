# Copy this file; rename the job label and service name together.
# Ordinary stateless HTTP service only. Stateful/GPU/system jobs need adaptation.

variable "image" {
  type = string
  default = "hashicorp/http-echo:1.0.0@sha256:fcb75f691c8b0414d670ae570240cbf95502cc18a9ba57e982ecac589760a186"
}

variable "replicas" {
  type    = number
  default = 1
  validation {
    condition     = var.replicas >= 1 && floor(var.replicas) == var.replicas
    error_message = "Replicas must be a positive integer."
  }
}

variable "memory_mb" {
  type    = number
  default = 64
  validation {
    condition     = var.memory_mb >= 1 && floor(var.memory_mb) == var.memory_mb
    error_message = "Memory reservation must be a positive integer in MB."
  }
}

variable "memory_max_mb" {
  type    = number
  default = 256
  validation {
    condition     = var.memory_max_mb == -1 || (var.memory_max_mb >= 1 && floor(var.memory_max_mb) == var.memory_max_mb)
    error_message = "Memory maximum must be -1 (unlimited) or a positive integer in MB."
  }
}

job "example-web" {
  datacenters = ["dc1"]
  namespace   = "default"
  type        = "service"

  group "web" {
    count          = var.replicas
    shutdown_delay = "10s" # Applies to the group-level service below.

    # Operational placement metadata; optional home clients are excluded.
    constraint {
      attribute = "${meta.location}"
      value     = "cloud"
    }

    spread {
      attribute = "${node.unique.name}"
      weight    = 100
    }

    network {
      mode = "bridge"
      port "http" {
        to           = 8080
        host_network = "tailscale"
      }
    }

    update {
      max_parallel      = 1
      canary            = 0
      health_check      = "checks"
      min_healthy_time  = "15s"
      healthy_deadline  = "5m"
      progress_deadline = "10m"
      auto_revert       = true
    }

    restart {
      attempts = 2
      interval = "30m"
      delay    = "15s"
      mode     = "fail"
    }

    reschedule {
      delay          = "30s"
      delay_function = "exponential"
      max_delay      = "10m"
      unlimited      = true
    }

    service {
      name         = "example-web"
      provider     = "consul"
      task         = "app"
      port         = "http"
      address_mode = "host"

      identity {
        aud = ["consul.io"]
        ttl = "1h"
      }

      check {
        name         = "http-ready"
        type         = "http"
        path         = "/"
        address_mode = "host"
        interval     = "10s"
        timeout      = "2s"
        on_update    = "require_healthy"
      }
    }

    task "app" {
      driver       = "docker"
      user         = "65534"
      kill_signal  = "SIGTERM"
      kill_timeout = "30s"

      config {
        image           = var.image
        args            = ["-listen=:8080", "-text=example-web"]
        ports           = ["http"]
        readonly_rootfs = true
        security_opt    = ["no-new-privileges:true"]
      }

      resources {
        cpu        = 100
        memory     = var.memory_mb
        memory_max = var.memory_max_mb # -1 needs Nomad >=1.11.2; oversubscription must be enabled.
      }

      logs {
        max_files     = 3
        max_file_size = 5
      }
    }
  }
}
