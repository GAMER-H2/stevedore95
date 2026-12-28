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

# The offline installer brings Docker along. It goes to /usr/local, away from any packages.
add_docker() {
  PATH="$PATH:/usr/sbin:/sbin" command -v iptables >/dev/null || {
    echo "Docker needs the program iptables. Install the package iptables first, for example from the USB stick or DVD of your Linux." >&2
    exit 1
  }
  echo "Installing Docker..."
  mkdir -p /usr/local/bin /usr/local/lib/stevedore95-docker /usr/local/lib/docker/cli-plugins
  files="containerd containerd-shim-runc-v2 ctr docker docker-init docker-proxy dockerd runc"
  echo "$files" >"$ours" # get.sh looks for this too. First, so that a broken attempt is repaired by the next.
  for f in $files; do install -m 0755 "docker/$f" /usr/local/bin/; done
  install -m 0755 docker/docker-compose /usr/local/lib/docker/cli-plugins/
  install -m 0644 docker/containerd.service docker/docker.service /etc/systemd/system/
  install -m 0644 docker/NOTICE.txt /usr/local/lib/stevedore95-docker/NOTICE.txt
  getent group docker >/dev/null || groupadd --system docker
  systemctl daemon-reload
  systemctl enable containerd docker >/dev/null 2>&1
  systemctl restart containerd docker || { journalctl -u containerd -u docker -n 20 --no-pager; exit 1; }
}
ours=/usr/local/lib/stevedore95-docker/files
if [ -d docker ]; then
  if [ -f "$ours" ]; then
    # Ours from before: only if it is another version, or doesn't run.
    [ "$(docker --version 2>/dev/null)" = "$(docker/docker --version)" ] && systemctl is-active --quiet containerd && systemctl is-active --quiet docker || add_docker
  elif ! command -v docker >/dev/null; then
    add_docker
  fi
fi
if ! docker compose version >/dev/null 2>&1; then
  if [ -d docker ]; then
    install -D -m 0755 docker/docker-compose /usr/local/lib/docker/cli-plugins/docker-compose
  fi
  docker compose version >/dev/null 2>&1 || {
    echo "Docker with the compose plugin is needed first. This installs it too:" >&2
    echo "  curl -fsSL https://raw.githubusercontent.com/GAMER-H2/stevedore95/main/get.sh | sh" >&2
    exit 1
  }
fi

fresh=1
[ -f /var/lib/stevedore95/config.json ] && fresh=0

install -m 0755 "$bin" /usr/local/bin/stevedore95.new
mv /usr/local/bin/stevedore95.new /usr/local/bin/stevedore95
# On some systems, such as AlmaLinux and openSUSE, sudo doesn't look in /usr/local/bin.
if command -v sudo >/dev/null && ! sudo sh -c 'command -v stevedore95' >/dev/null 2>&1; then
  ln -sf /usr/local/bin/stevedore95 /usr/bin/stevedore95
fi
install -m 0644 stevedore95.service /etc/systemd/system/stevedore95.service
if [ "$fresh" = 1 ]; then
  # Creates the settings with the terminal logging in as the person installing.
  /usr/local/bin/stevedore95 -init -user "${SUDO_USER:-root}"
fi
systemctl daemon-reload
systemctl enable stevedore95 >/dev/null 2>&1
systemctl restart stevedore95
sleep 2
systemctl is-active --quiet stevedore95 || { journalctl -u stevedore95 -n 20 --no-pager; exit 1; }

# Without a port in the address if we got port 80.
port=:9595
[ "$(systemctl show -p MainPID --value stevedore95)" = "$(ss -Hltnp 'sport = :80' | sed -n 's/.*pid=\([0-9]*\).*/\1/p' | head -1)" ] && port=
web=${port#:}
web=${web:-80}
echo
ip=$(ip -4 route get 1.1.1.1 2>/dev/null | sed -n 's/.* src \([0-9.]*\).*/\1/p')
[ -n "$ip" ] || ip=$(ip -4 -o addr show scope global | sed -n '1s/.* inet \([0-9.]*\).*/\1/p') # without internet
echo "Stevedore95 is running. Open one of these in a browser:"
echo "  http://${ip:-localhost}$port"
if command -v tailscale >/dev/null && ts="$(tailscale ip -4 2>/dev/null)" && [ -n "$ts" ]; then
  echo "  http://$ts$port  (over Tailscale)"
  echo "  http://$(uname -n)$port  (over Tailscale, if MagicDNS is on)"
fi
open=
if [ "$(firewall-cmd --state 2>/dev/null)" = running ]; then
  firewall-cmd --query-port="$web/tcp" >/dev/null 2>&1 || open="firewall-cmd --add-port=$web/tcp && sudo firewall-cmd --runtime-to-permanent"
elif ufw status 2>/dev/null | grep -q "^Status: active"; then
  ufw status | grep -q "^$web[/ ].*ALLOW" || open="ufw allow $web/tcp"
fi
[ -z "$open" ] || printf '\nThe firewall of this server blocks other computers. This lets them in:\n  sudo %s\n' "$open"
[ "$fresh" = 1 ] && echo "Enter the setup code shown above to create your account."
exit 0
