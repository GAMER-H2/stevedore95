#!/bin/sh
# Installs or updates Stevedore95. Run from the unpacked release folder:
#   sudo ./install.sh
set -eu

[ "$(id -u)" = 0 ] || { echo "Run this with sudo." >&2; exit 1; }
[ "$(uname -s)" = Linux ] || { echo "Stevedore95 runs on Linux." >&2; exit 1; }
command -v systemctl >/dev/null || { echo "systemd is required." >&2; exit 1; }

case "$(uname -m)" in
  x86_64) arch=amd64 ;;
  aarch64) arch=arm64 ;;
  *) echo "Unsupported processor: $(uname -m)" >&2; exit 1 ;;
esac
cd "$(dirname "$0")"
bin="stevedore95-linux-$arch"
[ -f "$bin" ] || { echo "$bin is missing from this folder." >&2; exit 1; }

if ! docker compose version >/dev/null 2>&1; then
  echo "Docker with the compose plugin is needed first:" >&2
  echo "  https://docs.docker.com/engine/install/ubuntu/" >&2
  exit 1
fi

fresh=1
[ -f /var/lib/stevedore95/config.json ] && fresh=0

install -m 0755 "$bin" /usr/local/bin/stevedore95.new
mv /usr/local/bin/stevedore95.new /usr/local/bin/stevedore95
install -m 0644 stevedore95.service /etc/systemd/system/stevedore95.service
if [ "$fresh" = 1 ]; then
  # Creates the settings with the terminal logging in as the person installing.
  /usr/local/bin/stevedore95 -init -user "${SUDO_USER:-root}"
fi
systemctl daemon-reload
systemctl enable stevedore95 >/dev/null 2>&1
systemctl restart stevedore95
sleep 1
systemctl is-active --quiet stevedore95 || { journalctl -u stevedore95 -n 20 --no-pager; exit 1; }

echo
echo "Stevedore95 is running: http://$(hostname -I | awk '{print $1}'):9595"
[ "$fresh" = 1 ] && echo "Enter the setup code shown above to choose a password."
exit 0
