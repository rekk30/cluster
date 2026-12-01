# Penpot MCP server, multi-user (remote) mode.
# Built from the Penpot repo tag matching the frontend/backend images, because
# @penpot/mcp on npm lags (2.17.0) and the userToken/stream protocol is version-coupled.
FROM node:22-bookworm-slim@sha256:c3de60bf2f9dd0ac6370e6117950ff62d6e339527e7472301c9c78a017978392 AS build

RUN apt-get update \
    && apt-get install -y --no-install-recommends git ca-certificates \
    && rm -rf /var/lib/apt/lists/*
RUN corepack enable

RUN git clone --depth 1 --branch 2.18.5 https://github.com/penpot/penpot.git /src

WORKDIR /src/mcp
RUN pnpm install --frozen-lockfile && pnpm run build

FROM node:22-bookworm-slim@sha256:c3de60bf2f9dd0ac6370e6117950ff62d6e339527e7472301c9c78a017978392

ENV NODE_ENV=production
WORKDIR /app
COPY --from=build /src/mcp /app/mcp

# The server resolves its data/ directory from the current working directory.
WORKDIR /app/mcp/packages/server

EXPOSE 4401 4402
CMD ["node", "/app/mcp/packages/server/dist/index.js", "--multi-user"]
