#!/usr/bin/env bash
# Keep the installed Certbot timer; validation and reload target the container.
set -euo pipefail
lineage=/etc/letsencrypt/renewal/zhangyuan.click.conf
backup=/opt/zhangyuan-site/renewal-before-container.conf
if [ ! -f "$backup" ]; then install -m 600 "$lineage" "$backup"; fi
python3 - "$lineage" <<'PY'
import sys
from configobj import ConfigObj
config = ConfigObj(sys.argv[1])
params = config['renewalparams']
params['authenticator'] = 'webroot'
params.pop('installer', None)
root = '/var/www/website-acme'
params['webroot_path'] = [root]
params['webroot_map'] = {domain: root for domain in ('zhangyuan.click', 'www.zhangyuan.click')}
config.write()
PY
cat > /etc/letsencrypt/renewal-hooks/deploy/zhangyuan-container <<'SH'
#!/bin/sh
set -eu
[ "${RENEWED_LINEAGE:-}" = /etc/letsencrypt/live/zhangyuan.click ] || exit 0
cd /opt/zhangyuan-site
docker compose exec -T nginx nginx -t
docker compose exec -T nginx nginx -s reload
SH
chmod 755 /etc/letsencrypt/renewal-hooks/deploy/zhangyuan-container
