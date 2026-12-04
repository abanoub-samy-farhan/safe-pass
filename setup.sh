#!/usr/bin/env bash
# Builds safe-pass as the invoking user and installs it to /usr/local/bin.
#   sudo bash setup.sh
set -euo pipefail

if [[ $EUID -ne 0 ]]; then
    echo "This script should be run with sudo: sudo bash setup.sh"
    exit 1
fi

if [ -z "${SUDO_USER:-}" ]; then
    echo "This script must be run via sudo, not directly as root"
    exit 1
fi

cd "$(dirname "$0")"

# find Go in the invoking user's environment (root's PATH often lacks it)
GO=$(sudo -u "$SUDO_USER" bash -lc 'command -v go' || true)
if [ -z "$GO" ]; then
    if command -v pacman >/dev/null 2>&1; then
        echo ":: Go not found, installing it with pacman"
        pacman -S --needed --noconfirm go
        GO=/usr/bin/go
    else
        echo "Go is not installed (see https://go.dev/doc/install)"
        exit 1
    fi
fi

# clipboard helper (wl-copy on Wayland, xclip on X11)
if command -v pacman >/dev/null 2>&1; then
    pacman -S --needed --noconfirm wl-clipboard xclip >/dev/null || true
elif command -v apt-get >/dev/null 2>&1; then
    apt-get install -y wl-clipboard xclip >/dev/null || true
fi

echo ":: Building safe-pass with $GO"
sudo -u "$SUDO_USER" "$GO" build -trimpath -ldflags "-s -w" -o safe-pass .
install -Dm755 safe-pass /usr/local/bin/safe-pass
rm -f safe-pass

echo ":: Installed /usr/local/bin/safe-pass"
echo ":: Next: sudo safe-pass init   (creates your key and master password)"
