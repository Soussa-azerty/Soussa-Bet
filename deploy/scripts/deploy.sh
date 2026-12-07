#!/usr/bin/env bash
# Rolling deploy of one environment (plan Task 2.5), VM by VM. Run by CI (.github/workflows/backend.yml) or an operator.
# Usage: VM_HOSTS="ssh-app1-staging.example.tn ssh-app2-staging.example.tn" deploy/scripts/deploy.sh staging <image@sha256:…>
# Needs: sops with the environment's age key (SOPS_AGE_KEY), ssh to each VM through Cloudflare Access, and for a
# private registry REGISTRY_USER + REGISTRY_TOKEN. Migrations run first, from the first VM (the database is private),
# unless SKIP_MIGRATE=1 (rollback.sh): they are expand/contract, so the running version keeps working meanwhile.
set -euo pipefail

usage="usage: deploy.sh staging|prod <image@sha256:…>"
env=${1:?$usage}
image=${2:?$usage}
: "${VM_HOSTS:?set VM_HOSTS to the ssh hostnames of the VMs}"
[[ $image == *@sha256:* ]] || { echo "deploy by digest only (the signed image), not $image" >&2; exit 2; }
secrets=${SECRETS_FILE:-deploy/secrets/$env.enc.yaml}
app_dir=${APP_DIR:-/opt/soussabet}
secrets_dir=${SECRETS_DIR:-/run/soussabet} # tmpfs on Debian: decrypted secrets never reach a disk
here=$(cd "$(dirname "$0")" && pwd)

remote() {
  local host=$1
  shift
  ssh -o BatchMode=yes "$host" "$@"
}
# One key of the sops file, decrypted in memory and written on the VM.
push_secret() { # host key file mode
  sops -d --extract "[\"$2\"]" "$secrets" | remote "$1" "sudo install -D -m $4 /dev/stdin $secrets_dir/$3"
}

first=${VM_HOSTS%% *}
for host in $VM_HOSTS; do
  echo "== $host"
  compose="sudo env API_IMAGE=$image SECRETS_DIR=$secrets_dir APP_DIR=$app_dir DEPLOY_ENV=$env VM_NAME=$host docker compose -f $app_dir/compose.yml"
  push_secret "$host" app_env app.env 600
  push_secret "$host" tunnel_env tunnel.env 600
  push_secret "$host" otel_env otel.env 600
  push_secret "$host" db_ca_pem db-ca.pem 644
  remote "$host" "sudo install -D -m 644 /dev/stdin $app_dir/compose.yml" < "$here/../compose/app.yml"
  remote "$host" "sudo install -D -m 644 /dev/stdin $app_dir/otel-collector.yaml" < "$here/../observability/otel-collector.yaml"
  if [ -n "${REGISTRY_TOKEN:-}" ]; then
    printf '%s' "$REGISTRY_TOKEN" | remote "$host" "sudo docker login ghcr.io -u ${REGISTRY_USER:?} --password-stdin" >/dev/null
  fi
  remote "$host" "$compose pull"
  remote "$host" "$compose up -d otel-collector"

  if [ "$host" = "$first" ] && [ "${SKIP_MIGRATE:-0}" != 1 ]; then
    push_secret "$host" migrate_env migrate.env 600
    remote "$host" "sudo docker run --rm --read-only --env-file $secrets_dir/migrate.env -v $secrets_dir/db-ca.pem:/etc/soussabet/db-ca.pem:ro $image migrate up"
  fi

  # This VM's tunnel replica leaves first, so Cloudflare sends its traffic to the other VMs while the api restarts.
  remote "$host" "$compose stop cloudflared"
  remote "$host" "$compose up -d --wait --wait-timeout 90 api"
  # Step 3b: only cloudflared may reach the api, so it must publish no port and stay off the host network.
  reach=$(remote "$host" "sudo docker inspect --format '{{.HostConfig.NetworkMode}} {{len .HostConfig.PortBindings}}' soussabet-api-1")
  [ "$reach" = "soussabet_edge 0" ] || { echo "$host: the api is reachable outside the tunnel ($reach)" >&2; exit 1; }
  remote "$host" "$compose up -d cloudflared"
  # The worker last: while it restarts, another VM's worker holds the leader lock (one VM: the jobs wait a moment).
  remote "$host" "$compose up -d worker"
  remote "$host" "cd $app_dir && { sudo cp -f current-image previous-image 2>/dev/null || true; } && echo $image | sudo tee current-image >/dev/null"
  if [ -n "${REGISTRY_TOKEN:-}" ]; then remote "$host" "sudo docker logout ghcr.io" >/dev/null; fi
done
echo "deployed $image to $env"
