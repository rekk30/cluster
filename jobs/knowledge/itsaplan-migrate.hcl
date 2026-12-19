# Applies pending SQL schema migrations to It's a Plan's Postgres database.
# Run once before deploying a new release: api, worker, and web expect the new
# schema, and Nomad has no cross-job dependency. The operator takes and verifies
# a pg_dump first, so the image's own pre-migration dump is skipped.
job "itsaplan-migrate" {
  namespace   = "default"
  datacenters = ["dc1"]
  type        = "batch"

  constraint {
    attribute = "${node.unique.name}"
    operator  = "="
    value     = "macbook16"
  }

  group "migrate" {
    count = 1

    network {
      mode = "bridge"
    }

    task "migrate" {
      logs {
        max_files     = 3
        max_file_size = 10
      }
      kill_timeout = "30s"
      driver       = "docker"

      config {
        image   = "ghcr.io/croffasia/itsaplan-api:2.0.0@sha256:824b702898ab8f757871051f401f1439a419712015088fe7ab6f91dcd65952db"
        command = "bun"
        args    = ["run", "packages/db/src/migrate.ts"]
      }

      template {
        destination = "secrets/itsaplan-migrate.env"
        env         = true
        perms       = "0600"
        data        = <<-EOF
{{ with nomadVar "nomad/jobs/itsaplan-migrate" }}
DATABASE_URL={{ .database_url | toJSON }}
{{ end }}
        EOF
      }

      env {
        # Operator pg_dump verified first; skip the image's container-local dump.
        SKIP_PRE_MIGRATION_BACKUP = "1"
      }

      resources {
        cpu        = 1000
        memory     = 1024
        memory_max = 2048
      }
    }
  }
}
