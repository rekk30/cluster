job "redis-ampere" {
  namespace   = "default"
  datacenters = ["dc1"]
  type        = "service"

  constraint {
    attribute = "${meta.provider}"
    operator  = "="
    value     = "oracle"
  }

  update {
    max_parallel     = 1
    canary           = 0
    auto_revert      = true
    min_healthy_time = "10s"
    healthy_deadline = "2m"
  }

  group "redis-ampere" {
    shutdown_delay = "10s"
    count          = 1

    volume "data" {
      type      = "host"
      read_only = false
      source    = "redis_data"
      attachment_mode = "file-system"
      access_mode     = "single-node-writer"
    }

    network {
      mode = "bridge"
      port "db" {
        host_network = "tailscale"
        static       = 6379
        to           = 6379
      }

      port "metrics" {
        host_network = "tailscale"
        static       = 9121
        to           = 9121
      }
    }

    service {
      name     = "redis-ampere"
      port     = "db"
      provider = "nomad"
      tags     = ["tcp", "cache", "single-node"]
      check {
        name     = "tcp-redis-ampere-6379"
        type     = "tcp"
        interval = "10s"
        timeout  = "2s"
      }
    }

    task "redis" {
      logs {
        max_files     = 3
        max_file_size = 5
      }
      kill_timeout = "60s"
      driver       = "docker"

      resources {
        cpu        = 1000
        memory     = 1024
        memory_max = 4096
      }

      volume_mount {
        volume      = "data"
        destination = "/data"
        read_only   = false
      }

      env {
        # Leave allocator, client buffers and process overhead below the 4 GiB task cap.
        MAXMEMORY = "3gb"
        EVICTION  = "allkeys-lfu"
      }

      config {
        cpu_hard_limit = true
        image          = "redis:8.2-alpine@sha256:94589dc90eb8b7eb920f3a9a6d85657e73fd20db61410719500b9c5ba0548d9a"
        ports          = ["db"]
        work_dir       = "/data"
        args           = ["redis-server", "/local/redis.conf"]
      }

      template {
        destination   = "local/redis.conf"
        change_mode   = "signal"
        change_signal = "SIGHUP"
        perms         = "0644"
        data          = <<-EOF
          dir /data
          dbfilename dump.rdb

          # Cache/queue optimized: fastest restart behavior, no persistence guarantees.
          save ""
          appendonly no

          io-threads 4
          io-threads-do-reads yes

          # Memory limits & eviction
          maxmemory {{ env "MAXMEMORY" }}
          maxmemory-policy {{ env "EVICTION" }}
          maxmemory-samples 10
          lazyfree-lazy-eviction yes
          lazyfree-lazy-expire yes
          lazyfree-lazy-server-del yes
          replica-lazy-flush yes

          # Throughput/latency tuning for internal Tailscale clients.
          tcp-backlog 4096
          tcp-keepalive 300
          timeout 0
          maxclients 20000
          hz 50
          dynamic-hz yes

          # Networking
          port 6379
          bind 0.0.0.0
        EOF
      }
    }

    task "redis-exporter" {
      logs {
        max_files     = 3
        max_file_size = 5
      }
      shutdown_delay = "10s"
      kill_timeout   = "30s"
      driver         = "docker"

      resources {
        cpu        = 100
        memory     = 128
        memory_max = 128
      }

      config {
        image      = "oliver006/redis_exporter:latest@sha256:6ca518a72f30f7f576ef92963de1b91d3c3f5fd3aeac949f878bfda183587820"
        force_pull = true
        ports      = ["metrics"]
        args       = ["--redis.addr=redis://100.100.1.52:6379"]
      }

      service {
        name     = "redis-ampere-metrics"
        port     = "metrics"
        provider = "nomad"
        tags     = ["metrics"]

        check {
          name     = "redis-ampere-metrics"
          type     = "http"
          path     = "/metrics"
          interval = "15s"
          timeout  = "5s"
        }
      }
    }
  }
}
