#!/bin/sh
# Removes Stevedore95. Apps, files, disks, merged drives, RAID arrays, backups and
# fstab entries are left alone. File sharing and scheduled jobs stop.
set -eu
[ "$(id -u)" = 0 ] || { echo "Run this with sudo." >&2; exit 1; }
systemctl disable --now stevedore95 2>/dev/null || true
rm -f /etc/systemd/system/stevedore95.service /usr/local/bin/stevedore95
[ ! -L /usr/bin/stevedore95 ] || rm -f /usr/bin/stevedore95
for unit in stevedore95-smb stevedore95-wsdd; do
  if [ -f "/etc/systemd/system/$unit.service" ]; then
    systemctl disable --now "$unit" 2>/dev/null || true
    rm -f "/etc/systemd/system/$unit.service"
  fi
done
# Accounts that only existed for file sharing. They have no home folder.
getent passwd | cut -d: -f1 | grep '^s95-' | while read -r u; do userdel "$u" || true; done
systemctl daemon-reload
rm -f /opt/stevedore95/AGENTS.md
rmdir /opt/stevedore95/programs/.staged /opt/stevedore95/programs /opt/stevedore95 2>/dev/null || true
echo "Removed. Your settings are still in /var/lib/stevedore95; delete that folder if you don't want them."
[ ! -d /opt/stevedore95 ] || echo "The programs you added, and what they saved, are still in /opt/stevedore95."
