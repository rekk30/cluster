FROM node:22-bookworm-slim@sha256:c3de60bf2f9dd0ac6370e6117950ff62d6e339527e7472301c9c78a017978392

RUN apt-get update \
    && apt-get install --yes --no-install-recommends git openssh-client \
    && rm -rf /var/lib/apt/lists/* \
    && npm install --global obsidian-headless@0.0.13 \
    && useradd --create-home --uid 1001 obsidian

USER obsidian
ENV HOME=/home/obsidian
ENTRYPOINT ["ob"]
