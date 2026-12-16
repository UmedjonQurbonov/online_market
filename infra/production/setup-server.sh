#!/bin/sh
# Готовит новый сервер Ubuntu 24.04. Запускать от root, можно повторно.
set -eu

[ "$(id -u)" = 0 ] || { echo "Запустите от root."; exit 1; }
[ -s /root/.ssh/authorized_keys ] || {
  echo "Сначала добавьте свой SSH-ключ: вход по паролю будет отключён."
  exit 1
}

apt-get update
DEBIAN_FRONTEND=noninteractive apt-get install -y docker.io docker-compose-v2 ufw unattended-upgrades
systemctl enable --now docker
docker compose version

cat >/etc/ssh/sshd_config.d/00-online-market.conf <<'CONF'
PasswordAuthentication no
KbdInteractiveAuthentication no
PermitRootLogin prohibit-password
CONF
sshd -t
systemctl reload ssh

cat >/etc/apt/apt.conf.d/20auto-upgrades <<'CONF'
APT::Periodic::Update-Package-Lists "1";
APT::Periodic::Unattended-Upgrade "1";
CONF

ufw allow OpenSSH
ufw allow 80/tcp
ufw allow 443/tcp
ufw allow 443/udp
ufw --force enable

install -d -m 700 /opt/online-market
[ -f /opt/online-market/.env ] || install -m 600 /dev/null /opt/online-market/.env

timedatectl set-timezone UTC
# 22:15 UTC - 03:15 в Душанбе.
cat >/etc/cron.d/online-market <<'CONF'
15 22 * * * root sh /opt/online-market/infra/production/backup.sh 2>&1 | logger -t online-market-backup
CONF
chmod 644 /etc/cron.d/online-market

echo "Сервер готов. Дальше: заполните /opt/online-market/.env (docs/production.md)."
