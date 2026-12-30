// The setup instructions for computers that back up to this server.
import type { Pc } from './types'

export const winPath = (host: string, share: string) => `\\\\${host.includes(':') ? host.replace(/[[\]]/g, '').replaceAll(':', '-') + '.ipv6-literal.net' : host}\\${share}`
export const macPath = (host: string, share: string) => `smb://${host}/${encodeURIComponent(share)}`
/** A link that opens a share, or a folder in it, with this user's name. */
export const smbLink = (host: string, share: string, user: string, rest = '') => macPath(`${encodeURIComponent(user)}@${host}`, share) + encoded(rest)
/** The same for a folder over SFTP. */
export const sftpLink = (host: string, port: string, user: string, path: string) => `sftp://${encodeURIComponent(user)}@${host}:${port}` + encoded(path)
const encoded = (path: string) => path.split('/').map((p) => p && '/' + encodeURIComponent(p)).join('')

/** Commands that connect a Linux computer to its space. */
export const linuxMount = (c: Pc, host: string) => `sudo mkdir -p /mnt/stevedore95
printf 'username=%s\\npassword=%s\\n' '${c.login}' '${c.password}' | sudo tee /etc/stevedore95-backup >/dev/null
sudo chmod 600 /etc/stevedore95-backup
echo '//${host}/${c.share} /mnt/stevedore95 cifs credentials=/etc/stevedore95-backup,uid=0,file_mode=0600,dir_mode=0700,noauto,nofail,_netdev,x-systemd.automount,x-systemd.idle-timeout=5min 0 0' | sudo tee -a /etc/fstab
sudo systemctl daemon-reload
sudo systemctl start mnt-stevedore95.automount`

/** Commands that make a daily backup with Kopia. The first one asks for a new password that encrypts the backup. */
export const linuxKopia = (folder = '/home') => `sudo mkdir -p /mnt/stevedore95/kopia
sudo kopia repository create filesystem --path /mnt/stevedore95/kopia
sudo kopia snapshot create ${folder}
printf '[Service]\\nType=oneshot\\nEnvironment=HOME=/root\\nExecStart=/usr/bin/kopia snapshot create --all\\n' | sudo tee /etc/systemd/system/stevedore95-backup.service
printf '[Timer]\\nOnCalendar=daily\\nPersistent=true\\n[Install]\\nWantedBy=timers.target\\n' | sudo tee /etc/systemd/system/stevedore95-backup.timer
sudo systemctl enable --now stevedore95-backup.timer`
