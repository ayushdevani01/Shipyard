# Agent image for ECS Fargate (x86_64): one task = one project's daemon, OpenCode
# and dev server. Built and pushed by deploy/prod/bin/install-release.sh from a
# context holding only: bin/shipyard-daemon, opencode/package*.json, start.sh.
FROM public.ecr.aws/docker/library/node:22-bookworm-slim

RUN apt-get update \
 && apt-get install -y --no-install-recommends git ca-certificates curl procps \
 && rm -rf /var/lib/apt/lists/*

WORKDIR /opt/shipyard
COPY bin/shipyard-daemon /opt/shipyard/bin/shipyard-daemon
COPY opencode/package.json opencode/package-lock.json /opt/shipyard/opencode/
RUN cd /opt/shipyard/opencode && npm ci --no-audit --no-fund
COPY start.sh /opt/shipyard/start.sh

# Unprivileged user. The project directory is an EFS access point that maps every
# file operation to the control-plane user, so the process uid does not matter there.
RUN chmod +x /opt/shipyard/bin/shipyard-daemon /opt/shipyard/start.sh \
 && mkdir -p /var/lib/shipyard/workspace \
 && chown -R node:node /var/lib/shipyard /opt/shipyard

# No secrets here: the image is shared by every project.
ENV HOME=/home/node \
    SHIPYARD_DAEMON_GRPC=0.0.0.0:50051 \
    SHIPYARD_HOOKS_LISTEN=0.0.0.0:9100 \
    SHIPYARD_WORK_DIR=/var/lib/shipyard/workspace \
    SHIPYARD_LOCAL_WORKSPACES=1 \
    SHIPYARD_PREVIEW_HOST=0.0.0.0 \
    SHIPYARD_MOCK_AGENTS=0 \
    SHIPYARD_FREE_MODELS_ONLY=1 \
    SHIPYARD_OPENCODE_REQUIRE_V2=1 \
    SHIPYARD_VALIDATE_SELECTION=1 \
    SHIPYARD_PREVIEW_ALLOWED_ORIGINS=preview.ship-yard.page

EXPOSE 50051 9100
USER node
CMD ["/opt/shipyard/start.sh"]
