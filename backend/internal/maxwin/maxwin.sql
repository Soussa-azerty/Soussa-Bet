-- name: MonthPaid :one
-- What a player has been paid in the month (its 1st), 0 without a row.
SELECT coalesce((SELECT paid FROM monthly_payouts WHERE player_id = @player_id AND month = @month), 0)::bigint;

-- name: AddPaid :exec
INSERT INTO monthly_payouts (player_id, month, paid) VALUES (@player_id, @month, @amount)
ON CONFLICT (player_id, month) DO UPDATE SET paid = monthly_payouts.paid + excluded.paid;

-- name: TakePaid :exec
-- A win taken back lowers the month it was paid in, never below 0.
UPDATE monthly_payouts SET paid = greatest(paid - @amount::bigint, 0) WHERE player_id = @player_id AND month = @month;
