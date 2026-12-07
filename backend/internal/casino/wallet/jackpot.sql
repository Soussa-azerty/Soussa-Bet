-- The weekly jackpot on the stake path (casino extras, piece 3; spec 2026-11-28 §3).

-- The earliest tier due and unwon, claimed for this stake: SKIP LOCKED lets a stake racing it take the next due tier
-- or none, without waiting, so a tier is never paid twice. drop_at is never returned.
-- name: ClaimJackpot :one
UPDATE jackpot_drops d SET won_by = @player_id::bigint, game_id = @game_id::bigint, won_at = @now::timestamptz
WHERE d.id = (SELECT j.id FROM jackpot_drops j WHERE j.won_at IS NULL AND j.drop_at <= @now::timestamptz
              ORDER BY j.drop_at, j.id LIMIT 1 FOR UPDATE SKIP LOCKED)
RETURNING d.id, d.tier, d.amount, d.stake_share_ppm, d.starts_at, d.ends_at;

-- name: SetJackpotPaid :exec
UPDATE jackpot_drops SET ledger_txn_id = @ledger_txn_id::bigint, paid = @paid::bigint WHERE id = @id;

-- The winner's in-app notification (topic money: the topics have no jackpot one).
-- name: InsertJackpotNotification :exec
INSERT INTO notifications (player_id, topic, template, data) VALUES (@player_id, 'money', 'jackpot_won', @data);
