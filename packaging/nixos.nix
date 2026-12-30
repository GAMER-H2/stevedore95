# Stevedore95 for NixOS. See "NixOS" in docs/guide.md.
#
# The program itself is in /opt/stevedore95/bin, so that its Updater can replace it.
# Everything it uses comes from here.
{ lib, pkgs, ... }:

let
  exe = "/opt/stevedore95/bin/stevedore95";
  arch = if pkgs.stdenv.hostPlatform.isAarch64 then "arm64" else "amd64";
  release = "https://github.com/GAMER-H2/stevedore95/releases/latest/download/stevedore95.tar.gz";

  # Gets the newest version if there is none yet.
  fetch = pkgs.writeShellScript "stevedore95-fetch" ''
    set -eu
    [ ! -x ${exe} ] || exit 0
    dir=$(mktemp -d)
    trap 'rm -rf "$dir"' EXIT
    curl -fL --retry 5 --retry-all-errors -o "$dir/a.tar.gz" "''${STEVEDORE95_URL:-${release}}"
    tar -xzf "$dir/a.tar.gz" -C "$dir"
    install -D -m 0755 "$dir/stevedore95/stevedore95-linux-${arch}" ${exe}
  '';

  # What each release of NixOS calls these differs.
  xvfb = pkgs.xvfb or pkgs.xorg.xvfb or pkgs.xorg.xorgserver;
in
{
  virtualisation.docker.enable = lib.mkDefault true;
  networking.firewall.allowedTCPPorts = [ 80 9595 445 2295 5357 ]; # the desktop and file sharing
  networking.firewall.allowedUDPPorts = [ 5353 3702 ]; # finding the server
  services.avahi = {
    enable = lib.mkDefault true;
    publish.enable = lib.mkDefault true;
    publish.addresses = lib.mkDefault true;
  };
  services.samba-wsdd.enable = lib.mkDefault true;

  environment.systemPackages = [
    (pkgs.writeShellScriptBin "stevedore95" ''exec ${exe} "$@"'')
    pkgs.mergerfs
    pkgs.mdadm
    pkgs.smartmontools
    pkgs.snapraid
    pkgs.samba
    xvfb
    pkgs.pulseaudio
  ];

  systemd.services.stevedore95 = {
    description = "Stevedore95 server desktop";
    after = [ "network-online.target" "docker.service" "local-fs.target" ];
    wants = [ "network-online.target" "docker.service" ];
    wantedBy = [ "multi-user.target" ];
    path = [
      "/run/wrappers"
      "/run/current-system/sw"
      pkgs.curl
      pkgs.e2fsprogs
      pkgs.git
      pkgs.gnutar
      pkgs.gzip
      pkgs.nix
      pkgs.openssh
      pkgs.rsync
      pkgs.util-linux
    ];
    serviceConfig = {
      ExecStartPre = fetch;
      ExecStart = exe;
      Restart = "on-failure";
      RestartSec = 3;
      TimeoutStartSec = "10min";
      StateDirectory = "stevedore95";
      StateDirectoryMode = "0700";
    };
  };
}
