variable "replicas" {
  type    = number
  default = 2

  validation {
    condition     = var.replicas == 1 || var.replicas == 2
    error_message = "Use one replica for the Ampere-first migration, then two for normal operation."
  }
}

job "coredns" {
  namespace   = "default"
  datacenters = ["dc1"]
  type        = "service"

  constraint {
    attribute = "${meta.provider}"
    operator  = "regexp"
    value     = "^(hostinger|oracle)$"
  }

  constraint {
    attribute = "${meta.location}"
    value     = "cloud"
  }

  constraint {
    attribute = "${meta.availability}"
    value     = "persistent"
  }

  group "coredns" {
    count          = var.replicas
    shutdown_delay = "10s"

    constraint {
      distinct_hosts = true
    }

    update {
      max_parallel     = 1
      canary           = 0
      min_healthy_time = "10s"
      auto_revert      = true
    }

    volume "coredns_config" {
      type      = "host"
      read_only = true
      source    = "coredns_config"
    }

    network {
      mode = "host"
      port "dns" {
        static       = 53
        host_network = "tailscale"
      }
      port "metrics" {
        static       = 9153
        host_network = "tailscale"
      }
    }

    task "coredns" {
      driver       = "docker"
      kill_timeout = "30s"

      logs {
        max_files     = 3
        max_file_size = 5
      }

      volume_mount {
        volume      = "coredns_config"
        read_only   = true
        destination = "/etc/coredns"
      }

      config {
        image        = "coredns/coredns:1.13.1@sha256:9b9128672209474da07c91439bf15ed704ae05ad918dd6454e5b6ae14e35fee6"
        network_mode = "host"
        args         = ["-conf", "/etc/coredns/Corefile"]
      }

      resources {
        cpu        = 100
        memory     = 128
        memory_max = 300
      }
    }

    service {
      name         = "coredns"
      port         = "dns"
      provider     = "nomad"
      address_mode = "host"
      tags         = ["private-dns"]

      check {
        name     = "dns-tcp"
        type     = "tcp"
        interval = "10s"
        timeout  = "2s"
      }
    }

    service {
      name         = "coredns-metrics"
      port         = "metrics"
      provider     = "nomad"
      address_mode = "host"

      check {
        type     = "tcp"
        interval = "10s"
        timeout  = "2s"
      }
    }
  }
}
