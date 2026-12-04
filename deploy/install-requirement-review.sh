#!/bin/sh
set -eu
cd "$(dirname "$0")"
install -o root -g root -m 0644 personal-hub-requirement-review.service personal-hub-requirement-review.timer /etc/systemd/system/
systemctl daemon-reload
systemctl enable --now personal-hub-requirement-review.timer
systemctl list-timers --all personal-hub-requirement-review.timer
