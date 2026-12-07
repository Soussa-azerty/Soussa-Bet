#!/usr/bin/env bash
# Edge smoke checks after `terraform apply` (Task 2.2 Step 9), the SPA deploy (Task 2.3 Step 5) and every deploy.
# Usage: DOMAIN=example.tn [VM_IPS="203.0.113.10 203.0.113.11"] deploy/smoke/edge.sh staging|prod
# Run it from a machine that is NOT on the hooks allowlist (a CI runner or a laptop). Needs curl; nmap for VM_IPS.
set -uo pipefail

env=${1:?usage: edge.sh staging|prod}
: "${DOMAIN:?set DOMAIN to the players domain, e.g. example.tn}"
if [ "$env" = prod ]; then
  player=$DOMAIN office=office.$DOMAIN hooks=hooks.$DOMAIN
else
  player=$env.$DOMAIN office=office-$env.$DOMAIN hooks=hooks-$env.$DOMAIN
fi

fails=0
check() {
  local name=$1
  shift
  if "$@"; then echo "ok   $name"; else echo "FAIL $name"; fails=$((fails + 1)); fi
}
# Status code and redirect target of one request, e.g. "302 https://team.cloudflareaccess.com/…".
status() { curl -sS -o /dev/null --max-time 15 -w '%{http_code} %{redirect_url}' "$@"; }
headers() { curl -sS -o /dev/null -D - --max-time 15 "$@" | tr -d '\r'; }

hsts() { headers "https://$player/" | grep -qi '^strict-transport-security: max-age=31536000; includesubdomains'; }
http_to_https() { [[ $(status "http://$player/") =~ ^30[18]\ https://$player/ ]]; }
office_needs_access() { [[ $(status "https://$office/") =~ ^302\ https://[a-z0-9-]+\.cloudflareaccess\.com/ ]]; }
hooks_refuse_strangers() { [[ $(status -X POST "https://$hooks/hooks/smoke") == "403 " ]]; }
content_type() { curl -sS -o /dev/null --max-time 15 -w '%{http_code} %{content_type}' "$@"; }
deep_link_serves_the_app() { [[ $(content_type "https://$player/account/verification") =~ ^200\ text/html ]]; }
# Any status (404 until M4 adds the route) as long as JSON comes back from Go, not the SPA's HTML.
api_reaches_go() { [[ $(content_type "https://$player/api/session") =~ ^[0-9]+\ application/json ]]; }
csp_present() { headers "https://$player/" | grep -qi "^content-security-policy: default-src 'self';"; }
assets_immutable() {
  local asset
  asset=$(curl -sS --max-time 15 "https://$player/" | grep -o '/assets/[^"]*\.js' | head -1)
  [ -n "$asset" ] && headers "https://$player$asset" | grep -qi '^cache-control: public, max-age=31536000, immutable'
}
# Ignored by .assetsignore, so the SPA fallback answers with index.html instead of the file.
design_sources_not_deployed() { [[ $(content_type "https://$player/LOGO.psd") =~ ^200\ text/html ]]; }
no_open_ports() {
  command -v nmap >/dev/null || { echo "     nmap is not installed"; return 1; }
  local ip open=0
  for ip in $VM_IPS; do
    if nmap -Pn -p- -T4 --open "$ip" | grep -q '/tcp *open'; then echo "     $ip has open TCP ports"; open=1; fi
  done
  return $open
}

check "HSTS on $player" hsts
check "http redirects to https on $player" http_to_https
check "$office asks for the Access login" office_needs_access
check "$hooks refuses a non-allowlisted IP (403)" hooks_refuse_strangers
check "deep link /account/verification serves the app" deep_link_serves_the_app
check "/api/session answers JSON from Go" api_reaches_go
check "CSP header on $player" csp_present
check "hashed assets cached for a year" assets_immutable
check "design sources (LOGO.psd) not deployed" design_sources_not_deployed
if [ -n "${VM_IPS:-}" ]; then
  check "no open TCP ports on $VM_IPS" no_open_ports
else
  echo "skip open-port scan (VM_IPS not set)"
fi

echo "$fails check(s) failed"
[ "$fails" -eq 0 ]
