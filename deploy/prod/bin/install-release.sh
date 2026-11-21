#!/bin/bash
# Install a release tarball from S3 and (re)start Shipyard. Runs as root on the
# instance (via SSM Run Command). Usage: install-release.sh <bucket> <s3-key>
set -euo pipefail
exec > >(tee -a /var/log/shipyard-release.log) 2>&1

BUCKET="$1"
KEY="$2"
ID="$(date +%Y%m%d%H%M%S)"
DIR="/opt/shipyard/releases/$ID"
export AWS_REGION="${AWS_REGION:-us-east-1}"

until [ -f /var/lib/shipyard/bootstrapped ]; do echo "waiting for bootstrap..."; sleep 10; done

echo "== $(date -u) installing $KEY as $ID"
mkdir -p "$DIR"
aws s3 cp "s3://$BUCKET/$KEY" /tmp/release.tgz --region "$AWS_REGION"
tar -xzf /tmp/release.tgz -C "$DIR"
rm -f /tmp/release.tgz
chmod +x "$DIR"/bin/*
find "$DIR" -name '*.sh' -exec chmod +x {} +

echo "== env"
"$DIR/deploy/prod/bin/render-env.sh"

# Fargate mode: agents run in their own tasks, so the control plane needs neither a
# local daemon nor a local OpenCode install.
FARGATE=0
[ -f /etc/shipyard/agent.env ] && FARGATE=1

if [ "$FARGATE" = 0 ]; then
  echo "== OpenCode (local daemon)"
  (cd "$DIR/scripts/opencode" && npm install --no-audit --no-fund)
  OC="$(find "$DIR/scripts/opencode/node_modules/@opencode/cli/bin" -maxdepth 1 -type f -name 'opencode*' | head -n1)"
  [ -n "$OC" ] || { echo "OpenCode binary not found"; exit 1; }
  chmod +x "$OC"
  echo "SHIPYARD_OPENCODE_BIN=/opt/shipyard/current/${OC#$DIR/}" > /etc/shipyard/opencode.env
  "$OC" --version
fi

echo "== pinned starter sources and live previews"
python3 "$DIR/scripts/import-cento.py" "$DIR/templates" "$DIR/scripts/cento-package-lock.json"
node "$DIR/scripts/build-starter-previews.mjs" "$DIR/templates"

# The dashboard is built and hosted by Vercel, independently of AWS releases.

if [ "$FARGATE" = 1 ]; then
  "$DIR/deploy/prod/bin/setup-agent-compute.sh" "$DIR" "$ID"
fi

echo "== services"
cp "$DIR"/deploy/prod/systemd/*.service /etc/systemd/system/
systemctl disable --now shipyard-ui.service 2>/dev/null || true
rm -f /etc/systemd/system/shipyard-ui.service /etc/shipyard/ui.env
systemctl mask shipyard-ui.service
systemctl daemon-reload

ln -sfn "$DIR" /opt/shipyard/current

docker compose --env-file /etc/shipyard/compose.env -f "$DIR/deploy/prod/docker-compose.yml" -p shipyard up -d
docker compose -p shipyard restart caddy

if [ "$FARGATE" = 1 ]; then
  systemctl disable --now shipyard-daemon 2>/dev/null || true
  systemctl enable shipyard-api
  systemctl restart shipyard-api
else
  systemctl enable shipyard-daemon shipyard-api
  systemctl restart shipyard-daemon shipyard-api
fi

echo "== verifying services"
healthy=0
for _ in {1..30}; do
  if systemctl is-active --quiet shipyard-api \
    && curl -fsS --max-time 3 http://127.0.0.1:8088/health >/dev/null; then
    healthy=1
    break
  fi
  sleep 2
done
if [ "$healthy" != 1 ]; then
  echo "Shipyard failed its local health checks" >&2
  exit 1
fi

# Keep the 3 newest releases after successful startup.
ls -1dt /opt/shipyard/releases/*/ | tail -n +4 | xargs -r rm -rf
echo "== done $ID (fargate=$FARGATE)"
