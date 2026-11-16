#!/bin/bash
# Prepare the Fargate agent backend on the control-plane instance: mount the EFS
# workspace (migrating existing local projects the first time), then build and push
# the agent image. Idempotent. Usage: setup-agent-compute.sh <release-dir> <release-id>
set -euo pipefail

DIR="$1"
ID="$2"
set -a
# shellcheck disable=SC1091
. /etc/shipyard/agent.env
set +a

REGION="${AWS_REGION:-us-east-1}"
WS=/var/lib/shipyard/workspace
EFS_HOST="${SHIPYARD_EFS_ID}.efs.${REGION}.amazonaws.com"
OPTS="nfsvers=4.1,rsize=1048576,wsize=1048576,hard,timeo=600,retrans=2,noresvport"

if ! command -v mount.nfs4 >/dev/null 2>&1; then
  apt-get update
  apt-get install -y nfs-common
fi

echo "== EFS workspace"
if ! mountpoint -q "$WS"; then
  SEED=/mnt/efs-seed
  mkdir -p "$SEED"
  mount -t nfs4 -o "$OPTS" "$EFS_HOST:/" "$SEED"
  if [ -z "$(ls -A "$SEED" 2>/dev/null)" ] && [ -n "$(ls -A "$WS" 2>/dev/null)" ]; then
    echo "migrating existing local workspaces to EFS"
    systemctl stop shipyard-api shipyard-daemon 2>/dev/null || true
    cp -a "$WS"/. "$SEED"/
    # Agent-created files were owned by another user; the control plane and every
    # task now act as shipyard:shipyard-ws, so normalise ownership and group access.
    chown -R shipyard:shipyard-ws "$SEED"
    chmod -R g+rwX "$SEED"
    umount "$SEED"
    mv "$WS" "$WS.pre-efs"
    install -d -o shipyard -g shipyard-ws -m 2775 "$WS"
  else
    umount "$SEED"
  fi
  grep -q " $WS " /etc/fstab || echo "$EFS_HOST:/ $WS nfs4 $OPTS,_netdev 0 0" >> /etc/fstab
  mount "$WS"
fi
chown shipyard:shipyard-ws "$WS"
chmod 2775 "$WS"
mountpoint -q "$WS" && echo "EFS mounted at $WS"

echo "== agent image"
REPO="$SHIPYARD_FARGATE_ECR_REPO"
IMAGE="$REPO:$ID"
CTX="$(mktemp -d)"
trap 'rm -rf "$CTX"' EXIT
mkdir -p "$CTX/bin" "$CTX/opencode"
cp "$DIR/bin/shipyard-daemon" "$CTX/bin/"
cp "$DIR/scripts/opencode/package.json" "$DIR/scripts/opencode/package-lock.json" "$CTX/opencode/"
cp "$DIR/deploy/agent/start.sh" "$CTX/start.sh"
aws ecr get-login-password --region "$REGION" | docker login --username AWS --password-stdin "${REPO%%/*}"
docker build -f "$DIR/deploy/agent/Dockerfile" -t "$IMAGE" "$CTX"
docker push "$IMAGE"
docker image prune -f >/dev/null

cat > /etc/shipyard/agent-image.env <<ENV
SHIPYARD_FARGATE_IMAGE=$IMAGE
SHIPYARD_EFS_UID=$(id -u shipyard)
SHIPYARD_EFS_GID=$(getent group shipyard-ws | cut -d: -f3)
ENV
chmod 0600 /etc/shipyard/agent-image.env
echo "agent compute ready: $IMAGE"
