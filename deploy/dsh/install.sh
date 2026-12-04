#!/bin/sh
set -eu
cd "$(dirname "$0")"
target=/opt/deepseek-harness/site-archive
install -d -o root -g root -m 0755 "$target"
install -o root -g root -m 0644 archive.mjs feed.py cordis.patch.yml "$target"
install -d -o root -g dsh-chat -m 0750 /var/lib/personal-hub-dsh
install -d -o root -g dsh-chat -m 2750 /var/lib/personal-hub-dsh/feed
install -d -o dsh-chat -g dsh-chat -m 0700 /var/lib/dsh-chat/site-archive
install -o root -g root -m 0644 personal-hub-dsh*.service personal-hub-dsh*.timer personal-hub-dsh*.socket /etc/systemd/system/
systemctl daemon-reload
systemctl start personal-hub-dsh-feed.service
systemctl enable --now personal-hub-dsh-feed.timer personal-hub-dsh-admin.socket
systemctl enable personal-hub-dsh.service
systemctl restart personal-hub-dsh.service
