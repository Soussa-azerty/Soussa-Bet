-- name: Notify :exec
-- Each payload is {"t": topic, "e": event, "d": data} (realtime.Notify; ledger's NotifyWallets writes the wallet
-- event the same way). PostgreSQL delivers it when the transaction commits, and never for one rolled back.
SELECT pg_notify('realtime', p) FROM unnest(@payloads::text[]) p;

-- name: Listen :exec
LISTEN realtime;
