job "orca-hub" {
  namespace   = "default"
  datacenters = ["dc1"]
  type        = "service"

  constraint {
    attribute = "${node.unique.name}"
    value     = "srv765031"
  }

  meta {
    ownership = "Authoritative Orca runtime on Ho; official Linux server tarball under Nomad; registry only, code and agents stay on execution hosts"
    data      = "/home/rekk/.orca reused so pairings, sessions and terminals survive updates and host moves"
    server    = "/opt/orca-server baseline; supervised remote updates stage slots under /home/rekk/.orca/.orca-remote"
    clients   = "Pair or open Orca Web at https://orca.private.2kb.zip/pair; admin page at /pair/manage. Service logs redact pairing links."
    webui     = "/opt/orca-server/out/web symlinks to ~/.orca-hub/web/current; wrapper syncs bundle to active server app version"
    memory    = "per-terminal systemd user scope cap: ORCA_TERMINAL_MEMORY_MAX=4G, ORCA_TERMINAL_MEMORY_SWAP_MAX=0"
  }

  group "hub" {
    count = 1

    network {
      mode = "host"
      port "http" {
        host_network = "tailscale"
        static       = 6768
      }
      port "pairpage" {
        host_network = "tailscale"
        static       = 6769
      }
    }

    task "orcad" {
      driver         = "raw_exec"
      user           = "rekk"
      kill_timeout   = "90s"
      shutdown_delay = "10s"

      config {
        command = "/bin/sh"
        args = [
          "${NOMAD_TASK_DIR}/orca-hub",
          "--supervise", # supervisor handles backoff restarts and update slots
          "--no-pairing", # don't print a startup pairing link; pair via /pair instead
          "--bind", "100.100.1.51",
          "--port", "6768",
          "--pairing-address", "https://orca.private.2kb.zip",
          "--refuse-public",
        ]
      }

      template {
        destination = "local/orca-hub"
        perms       = "0755"
        change_mode = "restart"
        data        = file("scripts/orca-hub.sh")
      }

      template {
        destination = "local/orca-pairpage.mjs"
        perms       = "0644"
        change_mode = "restart"
        data        = file("scripts/orca-pairpage.mjs")
      }

      template {
        destination = "local/orca-webclient-sync"
        perms       = "0755"
        change_mode = "restart"
        data        = file("scripts/orca-webclient-sync.sh")
      }

      env {
        HOME                = "/home/rekk"
        ORCA_USER_DATA_PATH = "/home/rekk/.orca"
        PATH                = "/opt/orca-server/bin:/home/rekk/.orca/cli/bin:/home/rekk/.local/bin:/usr/local/bin:/usr/bin:/bin"
        # Ho is a cloud host shared with ingress and data services; cap each terminal scope.
        ORCA_TERMINAL_MEMORY_MAX      = "4G"
        ORCA_TERMINAL_MEMORY_SWAP_MAX = "0"
      }

      # Advisory only under raw_exec; the supervisor owns the Orca server and terminal hosts.
      resources {
        cpu    = 1000
        memory = 1024
      }
    }
  }
}
