job "postgres" {
  namespace   = "default"
  datacenters = ["dc1"]
  type        = "service"

  constraint {
    attribute = "${meta.provider}"
    value     = "hostinger"
  }

  group "db" {
    shutdown_delay = "10s"
    count          = 1
    restart {
      attempts = 3
      interval = "30m"
      delay    = "10s"
      mode     = "fail"
    }

    update {
      max_parallel     = 1
      min_healthy_time = "10s"
      healthy_deadline = "5m"
      auto_revert      = false
      canary           = 0
    }

    network {
      mode = "bridge"
      port "db" {
        host_network = "tailscale"
        static       = 5432
        to           = 5432
      }
    }

    volume "pgdata" {
      type      = "host"
      read_only = false
      source    = "postgres_data"
    }

    service {
      name     = "postgres"
      port     = "db"
      provider = "consul"
      tags = [
        "database",
        "postgres",
        "private-dns",
      ]
      check {
        name     = "tcp-5432"
        type     = "tcp"
        interval = "10s"
        timeout  = "2s"
      }
    }

    task "postgres" {
      kill_timeout = "60s"
      driver       = "docker"

      config {
        image = "pgvector/pgvector:pg18@sha256:691673308c99d2161ba298736f3147f1f22d79de2fb7ec93ae9b4afcab870b62"
        ports = ["db"]
        args = [
          "postgres",
          "-c", "config_file=/local/postgres/postgresql.conf",
          "-c", "hba_file=/local/postgres/pg_hba.conf",
          "-c", "ident_file=/local/postgres/pg_ident.conf",
          "-c", "shared_buffers=512MB",
          "-c", "effective_cache_size=1536MB",
          "-c", "maintenance_work_mem=128MB",
          "-c", "work_mem=8MB",
          "-c", "max_connections=100",
          "-c", "wal_buffers=16MB",
          "-c", "min_wal_size=512MB",
          "-c", "max_wal_size=2GB",
          "-c", "checkpoint_completion_target=0.9",
          "-c", "random_page_cost=1.1",
          "-c", "effective_io_concurrency=200",
        ]
      }

      resources {
        cpu        = 1024
        memory     = 2048
        memory_max = 2048
      }

      volume_mount {
        volume      = "pgdata"
        destination = "/var/lib/postgresql/data"
        read_only   = false
      }

      template {
        destination = "local/postgres/postgresql.conf"
        change_mode = "restart"
        perms       = "0644"
        data        = file("config/postgres/postgresql.conf")
      }

      template {
        destination = "local/postgres/pg_hba.conf"
        change_mode = "restart"
        perms       = "0644"
        data        = file("config/postgres/pg_hba.conf")
      }

      template {
        destination = "local/postgres/pg_ident.conf"
        change_mode = "restart"
        perms       = "0644"
        data        = file("config/postgres/pg_ident.conf")
      }

      template {
        destination = "secrets/app.env"
        env         = true
        change_mode = "restart"
        perms       = "0600"
        data        = <<-EOF
{{ with nomadVar "nomad/jobs/postgres" }}
POSTGRES_USER={{ .postgres_user | toJSON }}
POSTGRES_PASSWORD={{ .postgres_password | toJSON }}
{{ end }}
EOF
      }

      env {
        TZ     = "Europe/Stockholm"
        PGDATA = "/var/lib/postgresql/data"
      }

      # Keep logs around a bit
      logs {
        max_files     = 5
        max_file_size = 50
      }
    }
  }
}
