#!/bin/sh
# Makes the offline installers: the release together with Docker, for servers without internet.
# "make release" runs this. Downloads are kept in release-cache.
set -eu
cd "$(dirname "$0")/.."
docker=29.10.2
compose=v5.8.1
sums="
6813af07af22b513006ef8c5a06ce9de8e19342274fdd300999ebd11ef5501d9  docker-29.10.2-x86_64.tgz
99b00c61e432feedd1c723fb95c9d8b639e7d46948d527346764f467611d205f  docker-29.10.2-aarch64.tgz
cf2713394ca63900da5d00e0be12045634cea93a504e1ab2f2ae24eed7f2d359  compose-v5.8.1-x86_64
e169103deb35aa6633a78eca0a2a0658275d573dd689a33c839c71badfa00cce  compose-v5.8.1-aarch64"
cache=release-cache
mkdir -p "$cache"
get() { [ -f "$cache/$2" ] || { curl -fsSL -o "$cache/$2.part" "$1" && mv "$cache/$2.part" "$cache/$2"; }; }
for a in x86_64 aarch64; do
  get "https://download.docker.com/linux/static/stable/$a/docker-$docker.tgz" "docker-$docker-$a.tgz"
  get "https://github.com/docker/compose/releases/download/$compose/docker-compose-linux-$a" "compose-$compose-$a"
done
echo "$sums" | sed '/^$/d' | (cd "$cache" && sha256sum -c --quiet)

for a in amd64 arm64; do
  case $a in amd64) m=x86_64 other=arm64 ;; arm64) m=aarch64 other=amd64 ;; esac
  work="release/offline-$a"
  mkdir -p "$work"
  cp -r release/stevedore95 "$work/"
  rm "$work/stevedore95/stevedore95-linux-$other"
  tar -xzf "$cache/docker-$docker-$m.tgz" -C "$work/stevedore95" # makes the folder docker
  install -m 0755 "$cache/compose-$compose-$m" "$work/stevedore95/docker/docker-compose"
  cp packaging/docker/* "$work/stevedore95/docker/"
  tar --owner=0 --group=0 -czf "release/stevedore95-offline-$a.tar.gz" -C "$work" stevedore95
  rm -rf "$work"
done
