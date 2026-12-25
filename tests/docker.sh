#!/bin/sh
set -eu
image=${1:-nunno-qa}
name=nunno-smoke-$$
envfile=$(mktemp)
trap 'docker rm -f "$name" >/dev/null 2>&1 || true; docker volume rm "$name" >/dev/null 2>&1 || true; rm -f "$envfile"' EXIT
{
 echo "APP_BASE_URL=https://qa.local"
 echo "APP_ALLOWED_HOSTS=qa.local"
 echo "ADMIN_USERNAME=qa"
 for key in ADMIN_INITIAL_PASSWORD ENCRYPTION_KEY SESSION_SECRET ANALYTICS_HASH_SECRET;do
 printf '%s=' "$key"
 od -An -N32 -tx1 /dev/urandom | tr -d ' \n'
 echo
 done
} > "$envfile"
docker volume create "$name" >/dev/null
docker run --name "$name" -d --network=none --cpus=1 -m 512m --env-file "$envfile" -v "$name:/data" "$image" >/dev/null
sleep 2
test "$(docker exec "$name" id -u)" = "10001"
docker exec "$name" wget -qO- http://127.0.0.1:8080/readyz
docker exec "$name" nunno backup
docker restart "$name" >/dev/null
sleep 2
docker exec "$name" nunno check
docker exec "$name" sh -c 'test -s /data/nunno.db && ls /data/backups/*.zip'
docker stats --no-stream --format "{{.MemUsage}}" "$name"
