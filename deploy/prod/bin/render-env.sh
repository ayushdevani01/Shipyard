#!/bin/bash
# Pull env files and GitHub App keys from SSM Parameter Store (SecureString)
# into /etc/shipyard. Runs as root on the instance, using the instance role.
set -euo pipefail

REGION="${AWS_REGION:-us-east-1}"
# Capture into a variable first: on this host the AWS CLI writes 0 bytes when its
# stdout is redirected straight to a file (pipes and $(...) work).
get() {
  local v
  v="$(aws ssm get-parameter --region "$REGION" --with-decryption --name "$1" --query Parameter.Value --output text)"
  [ -n "$v" ] && [ "$v" != "None" ] || { echo "empty parameter: $1" >&2; return 1; }
  echo "$v"
}

umask 077
get /shipyard/api.env     > /etc/shipyard/api.env
get /shipyard/daemon.env  > /etc/shipyard/daemon.env
get /shipyard/ui.env      > /etc/shipyard/ui.env
get /shipyard/compose.env > /etc/shipyard/compose.env

# Import/publish GitHub App keys are optional; skip any that were not pushed.
for app in import publish; do
  if aws ssm get-parameter --region "$REGION" --name "/shipyard/github-$app.pem" >/dev/null 2>&1; then
    get "/shipyard/github-$app.pem" > "/etc/shipyard/keys/github-$app.pem"
    chown root:shipyard "/etc/shipyard/keys/github-$app.pem"
    chmod 0640 "/etc/shipyard/keys/github-$app.pem"
  else
    rm -f "/etc/shipyard/keys/github-$app.pem"
  fi
done
# Agent compute settings (Fargate/EFS). Optional: without them the control plane
# keeps using the local daemon.
if aws ssm get-parameter --region "$REGION" --name /shipyard/agent.env >/dev/null 2>&1; then
  get /shipyard/agent.env > /etc/shipyard/agent.env
else
  rm -f /etc/shipyard/agent.env /etc/shipyard/agent-image.env
fi
chmod 0600 /etc/shipyard/*.env
echo "env rendered"
