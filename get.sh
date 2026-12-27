#!/bin/sh
# Installs or updates Stevedore95, and Docker if it isn't there yet:
#
#   curl -fsSL https://raw.githubusercontent.com/GAMER-H2/stevedore95/main/get.sh | sh
#
# Docker comes from its makers' own script, https://get.docker.com
set -eu

say() { printf '\n%s\n' "$*"; }
die() { printf '%s\n' "$*" >&2; exit 1; }
fetch() { # address, file
  if command -v curl >/dev/null; then curl -fL --retry 3 --progress-bar -o "$2" "$1"
  elif command -v wget >/dev/null; then wget -q -O "$2" "$1"
  else die "curl or wget is needed."; fi
}

# Docker that came from the USB stick gets no updates. It makes way for the packages, and comes back if that fails.
replace_docker() {
  say "Docker came from the offline installer. Replacing it with its normal packages, so that it gets updates. Your apps stop for a moment."
  old=/usr/local/lib/stevedore95-docker
  $sudo systemctl disable --now docker containerd
  $sudo mkdir -p "$old/bin"
  for f in $($sudo cat "$old/files"); do [ ! -e "/usr/local/bin/$f" ] || $sudo mv "/usr/local/bin/$f" "$old/bin/"; done
  $sudo mv /etc/systemd/system/docker.service /etc/systemd/system/containerd.service "$old/"
  $sudo mv /usr/local/lib/docker/cli-plugins/docker-compose "$old/"
  $sudo systemctl daemon-reload
  hash -r
  if $sudo sh "$tmp/docker.sh" && $sudo docker compose version >/dev/null 2>&1; then
    $sudo rm -rf "$old"
  else
    for f in "$old"/bin/*; do $sudo mv "$f" /usr/local/bin/; done
    $sudo mv "$old/docker.service" "$old/containerd.service" /etc/systemd/system/
    $sudo mv "$old/docker-compose" /usr/local/lib/docker/cli-plugins/
    $sudo systemctl daemon-reload
    $sudo systemctl enable --now containerd docker
    say "That didn't work, so the Docker from before is back."
  fi
}

# Everything is in a function, so that nothing runs if the download of this script breaks off.
main() {
  [ "$(uname -s)" = Linux ] || die "Stevedore95 runs on Linux. Run this on the server itself."
  command -v systemctl >/dev/null || die "Stevedore95 needs a Linux with systemd, such as Ubuntu."
  case "$(uname -m)" in x86_64 | aarch64) ;; *) die "Stevedore95 needs a 64-bit Intel, AMD or ARM processor. This one is $(uname -m)." ;; esac
  sudo=
  if [ "$(id -u)" != 0 ]; then
    command -v sudo >/dev/null || die "Run this as root."
    sudo=sudo
    sudo -v || die "This needs your password for sudo."
  fi
  tmp=$(mktemp -d)
  trap 'rm -rf "$tmp"' EXIT
  trap 'exit 1' INT TERM

  if [ -f /usr/local/lib/stevedore95-docker/files ] || ! command -v docker >/dev/null; then
    fetch https://get.docker.com "$tmp/docker.sh" || die "Docker's installer couldn't be downloaded. Is the server online?"
  fi
  if [ -f /usr/local/lib/stevedore95-docker/files ]; then
    replace_docker
  elif ! command -v docker >/dev/null; then
    say "Installing Docker..."
    $sudo sh "$tmp/docker.sh" || die "Docker couldn't be installed. See https://docs.docker.com/engine/install/"
  elif ! docker compose version >/dev/null 2>&1; then
    say "Adding the compose plugin to Docker..."
    # Docker's own packages and those of Ubuntu and Debian call it differently.
    command -v apt-get >/dev/null && $sudo apt-get update -q &&
      { $sudo apt-get install -y docker-compose-plugin || $sudo apt-get install -y docker-compose-v2 || $sudo apt-get install -y docker-compose; } || true
    docker compose version >/dev/null 2>&1 || die "Docker is missing its compose plugin. See https://docs.docker.com/compose/install/linux/"
  fi

  [ "${1:-}" != docker ] || return 0 # the Setup Wizard needs only this part

  say "Downloading Stevedore95..."
  fetch "${STEVEDORE95_URL:-https://github.com/GAMER-H2/stevedore95/releases/latest/download/stevedore95.tar.gz}" "$tmp/stevedore95.tar.gz" ||
    die "Stevedore95 couldn't be downloaded. Is the server online?"
  tar -xzf "$tmp/stevedore95.tar.gz" -C "$tmp"
  $sudo sh "$tmp/stevedore95/install.sh"
}
main "$@"
