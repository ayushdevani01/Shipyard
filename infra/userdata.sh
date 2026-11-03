#!/bin/bash
# First-boot setup for the Shipyard demo host (Ubuntu 24.04). Runs once as root.
set -euxo pipefail
exec > >(tee -a /var/log/shipyard-bootstrap.log) 2>&1

export DEBIAN_FRONTEND=noninteractive

# --- swap: 4 GB, the box has 4 GB RAM and builds spike -----------------------
if [ ! -f /swapfile ]; then
  fallocate -l 4G /swapfile
  chmod 600 /swapfile
  mkswap /swapfile
  swapon /swapfile
  echo '/swapfile none swap sw 0 0' >> /etc/fstab
fi
echo 'vm.swappiness=20' > /etc/sysctl.d/99-shipyard.conf
sysctl --system

# --- packages ------------------------------------------------------------
apt-get update
apt-get install -y ca-certificates curl gnupg unzip jq git openssl iptables \
  docker.io docker-compose-v2 build-essential python3
snap install aws-cli --classic || true

curl -fsSL https://deb.nodesource.com/setup_22.x | bash -
apt-get install -y nodejs

systemctl enable --now docker

# --- users ---------------------------------------------------------------
# shipyard       : control plane (API, UI). In the docker group (deploys user apps).
# shipyard-agent : daemon, OpenCode and project dev servers. NOT in docker group.
groupadd --system shipyard-ws || true
id shipyard >/dev/null 2>&1 || useradd --system --create-home --home-dir /var/lib/shipyard --shell /usr/sbin/nologin -G shipyard-ws,docker shipyard
id shipyard-agent >/dev/null 2>&1 || useradd --system --create-home --home-dir /var/lib/shipyard-agent --shell /usr/sbin/nologin -G shipyard-ws shipyard-agent

# Home dir must be traversable so shipyard-agent can reach the shared workspace.
chmod 0711 /var/lib/shipyard
install -d -o shipyard -g shipyard-ws -m 2775 /var/lib/shipyard/workspace
install -d -o shipyard -g shipyard -m 0755 /var/lib/shipyard/state
install -d -o root -g root -m 0755 /opt/shipyard/releases
install -d -o root -g root -m 0755 /etc/shipyard
install -d -o root -g shipyard -m 0750 /etc/shipyard/keys
install -d -o root -g root -m 0700 /etc/shipyard/tls

# --- origin TLS: self-signed wildcard. Cloudflare "Full" mode accepts it, ---
# --- and the security group only admits Cloudflare IPs.                  ---
if [ ! -f /etc/shipyard/tls/cert.pem ]; then
  openssl req -x509 -newkey rsa:2048 -nodes -days 3650 \
    -keyout /etc/shipyard/tls/key.pem -out /etc/shipyard/tls/cert.pem \
    -subj "/CN=ship-yard.page" \
    -addext "subjectAltName=DNS:ship-yard.page,DNS:*.ship-yard.page"
  chmod 644 /etc/shipyard/tls/cert.pem
  chmod 600 /etc/shipyard/tls/key.pem
fi

# --- firewall: keep the agent user away from cloud credentials and control ---
cat > /etc/systemd/system/shipyard-fw.service <<'UNIT'
[Unit]
Description=Shipyard agent egress restrictions
After=network-online.target docker.service
Wants=network-online.target

[Service]
Type=oneshot
RemainAfterExit=yes
ExecStart=/bin/sh -c 'iptables -C OUTPUT -d 169.254.169.254 -m owner --uid-owner shipyard-agent -j REJECT 2>/dev/null || iptables -I OUTPUT -d 169.254.169.254 -m owner --uid-owner shipyard-agent -j REJECT'
ExecStart=/bin/sh -c 'iptables -C OUTPUT -o lo -p tcp -m multiport --dports 2019,8088,27017 -m owner --uid-owner shipyard-agent -j REJECT 2>/dev/null || iptables -I OUTPUT -o lo -p tcp -m multiport --dports 2019,8088,27017 -m owner --uid-owner shipyard-agent -j REJECT'

[Install]
WantedBy=multi-user.target
UNIT
systemctl daemon-reload
systemctl enable --now shipyard-fw.service

touch /var/lib/shipyard/bootstrapped
echo "bootstrap complete"
