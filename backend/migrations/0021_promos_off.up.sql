-- Only cashback and the jackpot run for now
-- (user, 2026-12-07).
UPDATE promotions SET enabled = false
WHERE key IN ('welcome', 'casinoWelcome', 'acca',
              'prizeDrops', 'superOdds', 'friends');
