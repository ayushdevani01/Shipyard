# Shipyard agent MicroVM image (ARM64). One MicroVM runs one project's daemon,
# OpenCode, and the project's dev server. Build with scripts/microvm-image.ps1.
FROM public.ecr.aws/docker/library/node:22-bookworm-slim

RUN apt-get update \
 && apt-get install -y --no-install-recommends git ca-certificates curl procps \
 && rm -rf /var/lib/apt/lists/*

WORKDIR /opt/shipyard
COPY shipyard-daemon /opt/shipyard/bin/shipyard-daemon
COPY opencode/package.json opencode/package-lock.json /opt/shipyard/opencode/
RUN cd /opt/shipyard/opencode && npm ci --no-audit --no-fund
COPY start.sh /opt/shipyard/start.sh

# The daemon runs as the unprivileged "node" user; the MicroVM itself is the
# isolation boundary between projects.
RUN chmod +x /opt/shipyard/bin/shipyard-daemon /opt/shipyard/start.sh \
 && mkdir -p /workspace \
 && chown -R node:node /workspace /opt/shipyard

# Listen on all interfaces: the platform proxy reaches the VM over its network.
# Never put secrets here; this layer is shared by every MicroVM from this image.
ENV HOME=/home/node \
    SHIPYARD_DAEMON_GRPC=0.0.0.0:50051 \
    SHIPYARD_HOOKS_LISTEN=0.0.0.0:9100 \
    SHIPYARD_WORK_DIR=/workspace \
    SHIPYARD_LOCAL_WORKSPACES=1 \
    SHIPYARD_MOCK_AGENTS=0 \
    SHIPYARD_FREE_MODELS_ONLY=1 \
    SHIPYARD_OPENCODE_REQUIRE_V2=1 \
    SHIPYARD_VALIDATE_SELECTION=1 \
    SHIPYARD_PREVIEW_ALLOWED_ORIGINS=preview.ship-yard.page

EXPOSE 50051 9100
USER node
CMD ["/opt/shipyard/start.sh"]
