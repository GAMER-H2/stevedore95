#!/bin/sh
# Removes Stevedore95. Apps, disks, pools and fstab entries are left alone.
set -eu
[ "$(id -u)" = 0 ] || { echo "Run this with sudo." >&2; exit 1; }
systemctl disable --now stevedore95 2>/dev/null || true
rm -f /etc/systemd/system/stevedore95.service /usr/local/bin/stevedore95
systemctl daemon-reload
echo "Removed. Your settings are still in /var/lib/stevedore95; delete that folder if you don't want them."
