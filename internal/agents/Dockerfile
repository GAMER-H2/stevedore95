# What agents in a sandbox find besides their folder. Built on the server by internal/agents/sandbox.go.
FROM debian:trixie-slim
RUN apt-get update && apt-get install -y --no-install-recommends \
    build-essential ca-certificates curl diffutils file git jq less nodejs npm patch procps python3 python3-pip python3-venv ripgrep sqlite3 unzip xz-utils zip \
    && rm -rf /var/lib/apt/lists/*
