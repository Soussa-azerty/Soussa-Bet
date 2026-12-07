#!/usr/bin/env bash
# Local test of deploy.sh and rollback.sh (plan Task 2.5) on Docker Desktop: two real images pushed to a local
# registry (deploys go by digest), the dev PostgreSQL (deploy/compose/dev.yml on 5433), and stand-ins for the two
# things that need real accounts: `ssh` runs the command on this machine, `sops` prints fixtures.
# Usage, from the repo root with Docker Desktop running: bash deploy/scripts/deploy_test.sh
set -euo pipefail

root=$(pwd)
work=$(mktemp -d)
fakes=$work/bin
mkdir -p "$fakes" "$work/sops" "$work/app" "$work/secrets"
registry=localhost:5055
fails=0
check() {
  local name=$1
  shift
  if "$@"; then echo "ok   $name"; else echo "FAIL $name"; fails=$((fails + 1)); fi
}

cleanup() {
  API_IMAGE=x SECRETS_DIR=$work/secrets docker compose -f "$work/app/compose.yml" down >/dev/null 2>&1 || true
  docker rm -f sb-test-registry >/dev/null 2>&1 || true
}
trap cleanup EXIT

cat > "$fakes/ssh" <<'EOF'
#!/usr/bin/env bash
# Stand-in for ssh: drops the options and the host, logs and runs the command here (sudo does nothing).
while [[ $1 == -* ]]; do shift 2; done
shift
echo "$*" >> "$FAKE_SSH_LOG"
exec bash -c "sudo() { \"\$@\"; }; $*"
EOF
cat > "$fakes/sops" <<'EOF'
#!/usr/bin/env bash
# Stand-in for `sops -d --extract '["key"]' file`: prints the fixture for that key.
key=${3#'["'}
cat "$FAKE_SOPS_DIR/${key%'"]'}"
EOF
chmod +x "$fakes/ssh" "$fakes/sops"

db_url='postgres://postgres:postgres@host.docker.internal:5433/soussabet?sslmode=disable'
printf 'ENV=staging\nTRUST_CLOUDFLARE=true\nDATABASE_URL=%s\nHOST_PLAYER=staging.example.tn\nHOST_OFFICE=office-staging.example.tn\nHOST_HOOKS=hooks-staging.example.tn\n' "$db_url" > "$work/sops/app_env"
# Sign-in fails closed outside dev (Task 4.8): a throwaway keyring and fake Access/Turnstile values.
key=$(head -c 32 /dev/urandom | base64)
printf 'KEYRING=%s\nACCESS_TEAM_DOMAIN=test.cloudflareaccess.com\nACCESS_AUD=test-aud\nTURNSTILE_SECRET=test-secret\n' \
  "$(printf '{"current":"k1","keys":{"k1":"%s"},"mac":"%s"}' "$key" "$key" | base64 | tr -d '\n')" >> "$work/sops/app_env"
printf 'DATABASE_URL=%s\n' "$db_url" > "$work/sops/migrate_env"
printf 'TUNNEL_TOKEN=not-a-real-token\n' > "$work/sops/tunnel_env" # cloudflared fails to connect, as it should here
: > "$work/sops/db_ca_pem"
# Nothing listens there: exports fail and the collector keeps running.
printf 'GRAFANA_OTLP_ENDPOINT=http://127.0.0.1:9/otlp\nGRAFANA_OTLP_AUTH=dGVzdDp0ZXN0\n' > "$work/sops/otel_env"

docker compose -f deploy/compose/dev.yml up -d --wait >/dev/null
docker run -d --rm --name sb-test-registry -p 5055:5000 registry:3.1.2 >/dev/null
for v in one two; do
  docker build -q --build-arg GIT_SHA=$v -t $registry/soussabet-api:$v backend >/dev/null
  docker push -q $registry/soussabet-api:$v >/dev/null
done
digest() { docker inspect --format '{{index .RepoDigests 0}}' "$registry/soussabet-api:$1"; }
one=$(digest one)
two=$(digest two)

export PATH="$fakes:$PATH" FAKE_SSH_LOG=$work/ssh.log FAKE_SOPS_DIR=$work/sops
export VM_HOSTS=vm1 APP_DIR=$work/app SECRETS_DIR=$work/secrets SECRETS_FILE=unused
running() { docker inspect --format '{{.Config.Image}}' soussabet-api-1 2>/dev/null; }
version() { MSYS_NO_PATHCONV=1 docker exec soussabet-api-1 /soussabet version 2>/dev/null; } # Git Bash would rewrite /soussabet

refuses_tag() {
  local code=0
  bash deploy/scripts/deploy.sh staging "$registry/soussabet-api:one" >/dev/null 2>&1 || code=$?
  [[ $code == 2 ]]
}
check "a tag without a digest is refused (exit 2)" refuses_tag

: > "$FAKE_SSH_LOG"
bash deploy/scripts/deploy.sh staging "$one" > "$work/deploy1.log" 2>&1 || { tail -20 "$work/deploy1.log"; exit 1; }
runs() { [[ $(running) == "$1" && $(version) == "$2" ]]; }
check "first deploy runs image one" runs "$one" one
check "first deploy ran the migrations" grep -q "migrate up" "$FAKE_SSH_LOG"
# The worker (jobs, behind the leader lock) runs the same image as the api, off the host network, publishing no port.
worker_runs() {
  [[ $(docker inspect --format '{{.Config.Image}} {{.State.Running}} {{len .HostConfig.PortBindings}} {{.HostConfig.NetworkMode}}' soussabet-worker-1 2>/dev/null) == "$1 true 0 soussabet_edge" ]]
}
check "first deploy starts the worker on image one, publishing no port" worker_runs "$one"
# What the VM is told to do (NTFS has no Unix modes, so the file on this PC always reads 644).
check "app.env is written 0600" grep -q "install -D -m 600 /dev/stdin $work/secrets/app.env" "$FAKE_SSH_LOG"

bash deploy/scripts/deploy.sh staging "$two" > "$work/deploy2.log" 2>&1 || { tail -20 "$work/deploy2.log"; exit 1; }
check "second deploy runs image two" runs "$two" two
check "second deploy moves the worker to image two" worker_runs "$two"
check "it remembers image one for rollback" test "$(cat "$work/app/previous-image")" = "$one"

: > "$FAKE_SSH_LOG"
start=$SECONDS
bash deploy/scripts/rollback.sh staging > "$work/rollback.log" 2>&1 || { tail -20 "$work/rollback.log"; exit 1; }
took=$((SECONDS - start))
check "rollback with no argument returns to image one" runs "$one" one
check "rollback returns the worker to image one" worker_runs "$one"
check "rollback skips the migrations" bash -c "! grep -q 'migrate up' '$FAKE_SSH_LOG'"
check "rollback under 5 minutes (${took}s)" test "$took" -lt 300
check "the VM's tunnel replica stops before its api restarts" grep -q "stop cloudflared" "$FAKE_SSH_LOG"
# A deploy that fails half-way (the new api never gets healthy): rollback with no argument returns to the last
# good image (one), not to the version before it (two, which the rollback above replaced).
printf 'FROM %s\nHEALTHCHECK --interval=2s --timeout=1s --start-period=1s --retries=2 CMD ["/soussabet", "health", "http://127.0.0.1:9/"]\n' "$one" |
  docker build -q -t $registry/soussabet-api:bad - >/dev/null
docker push -q $registry/soussabet-api:bad >/dev/null
bad=$(digest bad)
failed_deploy() { ! bash deploy/scripts/deploy.sh staging "$bad" > "$work/deploy-bad.log" 2>&1; }
check "a deploy whose api never gets healthy fails" failed_deploy
bash deploy/scripts/rollback.sh staging > "$work/rollback2.log" 2>&1 || { tail -20 "$work/rollback2.log"; exit 1; }
check "rollback after a failed deploy returns to the last good image" runs "$one" one

collector() { [[ $(docker inspect --format '{{.State.Running}} {{len .HostConfig.PortBindings}}' soussabet-otel-collector-1 2>/dev/null) == "true 0" ]]; }
check "the collector runs and publishes no port" collector

docker compose -f deploy/compose/dev.yml stop >/dev/null
cd "$root"
echo "$fails check(s) failed"
[ "$fails" -eq 0 ]
