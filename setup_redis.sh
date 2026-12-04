#!/usr/bin/env bash
# Installs and starts a Redis-compatible database for safe-pass.
#   Arch Linux    -> valkey (Arch replaced redis with valkey in [extra])
#   Debian/Ubuntu -> redis from packages.redis.io
set -euo pipefail

if [[ $EUID -ne 0 ]]; then
    echo "Run this script with sudo: sudo bash setup_redis.sh"
    exit 1
fi

if command -v pacman >/dev/null 2>&1; then
    echo ":: Arch Linux detected, installing valkey"
    pacman -S --needed --noconfirm valkey
    systemctl enable --now valkey.service
    SERVICE=valkey
elif command -v apt-get >/dev/null 2>&1; then
    echo ":: Debian/Ubuntu detected, installing redis"
    apt-get install -y lsb-release curl gpg
    curl -fsSL https://packages.redis.io/gpg | gpg --dearmor --yes -o /usr/share/keyrings/redis-archive-keyring.gpg
    chmod 644 /usr/share/keyrings/redis-archive-keyring.gpg
    echo "deb [signed-by=/usr/share/keyrings/redis-archive-keyring.gpg] https://packages.redis.io/deb $(lsb_release -cs) main" \
        > /etc/apt/sources.list.d/redis.list
    apt-get update
    apt-get install -y redis
    systemctl enable --now redis-server
    SERVICE=redis-server
else
    echo "Unsupported distribution: install Redis or Valkey manually and make sure it listens on localhost:6379"
    exit 1
fi

echo ":: $SERVICE is $(systemctl is-active "$SERVICE")"
