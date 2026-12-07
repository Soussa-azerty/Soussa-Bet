# DDoS and extortion (M13 Task 13.5 Step 3)

Betting sites get attacked and ransom notes. The origin opens no ports (Cloudflare Tunnel), so attacks land on
Cloudflare's edge: the levers are all there. Don't answer or pay a ransom note; keep it for the incident notes.

## Signs

A traffic spike on the Cloudflare dashboard (Security → Events / Analytics), rate-limit blocks climbing, `Api5xxRate`
or rising latency at the origin, players and counters reporting the site slow or down.

## Levers, in order

1. **Look at what's hitting.** Cloudflare Security Events: which host (player, office, hooks), paths, countries, ASNs,
   user agents. Most floods have a shape a custom rule can match.
2. **Tighten the rate limits** (`deploy/terraform/cloudflare/ratelimit.tf`, Business: 5 rules). Today: sign-in 60/min
   per visitor (block 10 min), sign-up and reset 20/10 min (block 1 h), player API 1,200/min (block 1 min), office API
   600/min (block 10 min), hooks 6,000/min per IP (block 1 min). Many Tunisian players share carrier IPs (NAT), so
   lower carefully and watch real players' 429s. In an emergency the dashboard is faster than Terraform: change it
   there, then put the same values in Terraform the same day, or the next apply undoes it.
3. **A custom WAF rule** blocking or challenging the attack's shape (paths, ASN, country, user agent). The hooks host
   already allows only provider IPs; the office host only Access users.
4. **Under Attack mode** (Security settings, zone-wide): every browser gets a JavaScript challenge first. It breaks
   provider callbacks to the hooks host unless they're exempt (the hooks host has no bot features; check a test
   callback goes through), and the SSE stream reconnects through the challenge. Use it when 1–3 aren't enough;
   turn it off once traffic is back to normal.
5. **Waiting Room:** verify plan availability with Cloudflare first (the plan's note; not checked on Business). It
   queues players instead of failing them under real load as well.

## Talking to people

Players and counters: the site is slow because of an attack, money is safe (there's no status page yet:
[STATUS PAGE]). Cloudflare support [CLOUDFLARE SUPPORT] for an attack the levers don't stop.

Call: on-call engineer; the owner if the site is down for more than 15 minutes or a ransom note arrived.
