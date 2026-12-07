#!/usr/bin/env bash
# Roll one environment back (plan Task 2.5): redeploy an earlier image, VM by VM, without migrations.
# Usage: VM_HOSTS="…" deploy/scripts/rollback.sh staging|prod [image@sha256:…]
# Without an image it reads the first VM: if its api isn't running current-image (the last deploy failed half-way),
# it returns to current-image, the last one that deployed fine; otherwise to previous-image, the one before it.
set -euo pipefail

env=${1:?usage: rollback.sh staging|prod [image@sha256:…]}
: "${VM_HOSTS:?set VM_HOSTS to the ssh hostnames of the VMs}"
image=${2:-}
if [ -z "$image" ]; then
  dir=${APP_DIR:-/opt/soussabet}
  { read -r current; read -r previous; read -r running; } < <(ssh -o BatchMode=yes "${VM_HOSTS%% *}" \
    "cat $dir/current-image; cat $dir/previous-image 2>/dev/null || echo; sudo docker inspect --format '{{.Config.Image}}' soussabet-api-1 2>/dev/null || echo")
  if [ "$running" != "$current" ]; then image=$current; else image=$previous; fi
  [ -n "$image" ] || { echo "no earlier image recorded on ${VM_HOSTS%% *}; pass one" >&2; exit 2; }
  echo "rolling back to $image"
fi
SKIP_MIGRATE=1 exec "$(dirname "$0")/deploy.sh" "$env" "$image"
