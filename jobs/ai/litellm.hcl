job "litellm" {
  namespace = "default"
  update {
    max_parallel = 1
    canary       = 0
    auto_revert  = true
  }
  datacenters = ["dc1"]
  type        = "service"

  constraint {
    attribute = "${meta.provider}"
    value     = "hostinger"
  }

  group "litellm" {
    count = 1

    network {
      mode = "bridge"

      port "http" {
        host_network = "tailscale"
        to           = 4000
      }
    }

    task "litellm" {
      shutdown_delay = "10s"
      kill_timeout   = "30s"
      driver         = "docker"

      config {
        image      = "ghcr.io/berriai/litellm:v1.102.1@sha256:87f34979b9f8cb274fac90ca8a4fdda07d8480de22755562a26adeb95ce20d02"
        force_pull = false
        ports      = ["http"]
        args       = ["--config", "/local/config.yaml", "--port", "4000", "--host", "0.0.0.0"]
      }

      template {
        destination = "secrets/app.env"
        env         = true
        change_mode = "restart"
        perms       = "0600"
        data        = <<-EOF
{{ with nomadVar "nomad/jobs/litellm" }}
QWEN_RERANKER_API_KEY={{ .qwen_reranker_api_key | toJSON }}
QWEN_CHAT_API_KEY={{ .qwen_chat_api_key | toJSON }}
LITELLM_SALT_KEY={{ .litellm_salt_key | toJSON }}
LITELLM_MASTER_KEY={{ .litellm_master_key | toJSON }}
DATABASE_URL={{ .database_url | toJSON }}
{{ end }}
EOF
      }

      env {
        TZ                = "Europe/Stockholm"
        PYTHONPATH        = "/local"
        STORE_MODEL_IN_DB = "true"
      }

      template {
        destination = "local/config.yaml"
        change_mode = "restart"
        perms       = "0600"
        data        = <<-EOF
          model_list:
            - model_name: jina-reranker-v3.5
              litellm_params:
                model: cohere/jina-reranker-v3.5
                api_base: http://100.96.114.116:18085
                api_key: os.environ/QWEN_RERANKER_API_KEY

            - model_name: strata-iq3-xxs
              litellm_params:
                model: openai/qwen3.8-flash-next-gyro-m-abliterated
                api_base: http://100.100.2.2:18089/v1
                api_key: os.environ/QWEN_CHAT_API_KEY
                max_tokens: 16384
                timeout: 1800
                num_retries: 0
              model_info:
                mode: chat
                max_input_tokens: 262144
                max_output_tokens: 16384
                supports_vision: true
                supports_function_calling: true

          general_settings:
            master_key: os.environ/LITELLM_MASTER_KEY
            database_url: os.environ/DATABASE_URL
            store_model_in_db: true
            store_prompts_in_spend_logs: true
          litellm_settings:
            callbacks:
              - prometheus
              - system_message_normalizer.handler
            drop_params: true
            request_timeout: 1800
            turn_off_message_logging: false
            json_logs: true
            set_verbose: true
        EOF
      }

      template {
        destination = "local/system_message_normalizer.py"
        change_mode = "restart"
        perms       = "0644"
        data        = <<-EOF
          import json
          import re

          from litellm.integrations.custom_logger import CustomLogger


          class SystemMessageNormalizer(CustomLogger):
              async def async_pre_call_hook(self, user_api_key_dict, cache, data, call_type):
                  messages = data.get("messages", [])
                  def date_context(message):
                      return (
                          data.get("model") in {"strata-iq3-xxs", "qwen3.8-flash-next-iq3_xxs", "openai/qwen3.8-flash-next-iq3_xxs",
                                                "qwen3.8-flash-next-gyro-m-abliterated", "openai/qwen3.8-flash-next-gyro-m-abliterated"}
                          and message.get("role") == "system"
                          and isinstance(message.get("content"), str)
                          and re.fullmatch(
                              r"Today's date: (Sun|Mon|Tue|Wed|Thu|Fri|Sat) (Jan|Feb|Mar|Apr|May|Jun|Jul|Aug|Sep|Oct|Nov|Dec) \d{2} \d{4}",
                              message["content"],
                          ) is not None
                      )
                  system_messages = [message for message in messages if message.get("role") == "system" and not date_context(message)]
                  if not system_messages:
                      return data

                  def content(message):
                      value = message.get("content", "")
                      return value if isinstance(value, str) else json.dumps(value)

                  first = {**system_messages[0], "content": "\n\n".join(content(message) for message in system_messages)}
                  data["messages"] = [first, *(message for message in messages if message.get("role") != "system" or date_context(message))]
                  return data


          handler = SystemMessageNormalizer()
        EOF
      }

      resources {
        cpu        = 400
        memory     = 1536
        memory_max = 3072
      }

      service {
        name     = "litellm"
        port     = "http"
        provider = "nomad"
        tags = [
          "traefik.enable=true",
          "traefik.http.routers.litellm.rule=Host(`litellm.private.2kb.zip`)",
          "traefik.http.routers.litellm.entrypoints=websecure-private",
          "traefik.http.routers.litellm.tls=true",
        ]

        check {
          name     = "litellm-http"
          type     = "http"
          path     = "/"
          interval = "15s"
          timeout  = "3s"
        }
      }

      logs {
        max_files     = 5
        max_file_size = 50
      }
    }
  }
}
