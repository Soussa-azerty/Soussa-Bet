# Deploy rollback (M13 Task 13.5; scripts from Task 2.5)

Rollback = redeploy an earlier image, VM by VM, without migrations (migrations are expand/contract, so the previous
version runs on the newer schema). Measured locally: 11–12 s per VM (`deploy/scripts/deploy_test.sh`).

## When

A release made things worse: `Api5xxRate`, errors on one product, wrong money, a broken page. Roll back first, find
the cause after: the release is in Git and its image stays in the registry.

## How

```sh
VM_HOSTS="ssh-app1.[DOMAIN] ssh-app2.[DOMAIN]" deploy/scripts/rollback.sh prod            # the image before
VM_HOSTS="…" deploy/scripts/rollback.sh prod <image@sha256:…>                             # a chosen image
```

Without an image, `rollback.sh` reads the first VM: if its api isn't running `current-image` (the last deploy failed
half-way), it goes back to `current-image`, the last one that deployed fine; otherwise to `previous-image`, the one
before it. It runs `deploy.sh` with `SKIP_MIGRATE=1`: per VM, pull, stop that VM's cloudflared (Cloudflare sends
traffic to the other replica), start the api and wait for its health check, start cloudflared again.
Needs: ssh to each VM through Cloudflare Access, sops with the environment's `age` key (`SOPS_AGE_KEY`).

## Check

- `ApiNotReady` and `Api5xxRate` clear; the api's logs show the old version.
- The worker: `deploy/compose/app.yml` doesn't run it yet (only api, cloudflared and the collector; Task 13.1 adds
  it). Once it does, check it rolled back too ("worker leading" logs its version): a worker left on the new version
  keeps running jobs with it.
- Frontend: the SPA is deployed separately (`npx cf deploy`); if the release changed it, redeploy the previous build
  from its tag.

## A migration can't be rolled back

`rollback.sh` never runs down migrations. If the new schema itself is the problem, stop and write a forward fix:
a down migration on production data needs the owner's go and a backup taken just before
([restore.md](restore.md)).

Call: on-call engineer; tell [INCIDENT CHANNEL].
