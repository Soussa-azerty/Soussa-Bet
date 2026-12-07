# Counter fraud (M13 Task 13.5 Step 2)

Counters pay cash against a player's cash-out code (6 digits, HMAC-stored, kept for [N] hours) or against an SMS code
sent to the player at the desk. The risks: someone guessing codes, a counter colluding with players, a counter paying
out more than its players hold.

## Code lockouts (alert `CashOutCodeLockout`)

Five wrong codes in 10 minutes lock that staff session's code checks for 15 minutes and page.

1. Who and where: `audit_log` action `counter.code_lock` (the owner's audit page, `GET /api/office/audit`): the staff
   account, its counter, the time.
2. The same desk's earlier wrong codes (one confused customer, or many guesses?), and other counters at the same time
   (someone moving between desks).
3. Ask the counter's super admin to call the desk.

Stop the damage: if it looks like guessing, pause the staff account (owner or its super admin:
`POST /api/office/accounts/{id}/pause`; every session ends, sign-in refused). Resume with `.../resume`.

## Unusual cash-outs per counter

Look at, per counter and day: cash-outs paid (count and total), the drawer (the counter dashboard), the share paid to
players who signed up at that counter the same week, and payouts just under the daily limit [AMOUNT]. Compare with the
counter's own past weeks and with other counters. Today these are read from the reports pages and the audit log; no
alert watches them yet.

## Pausing a counter

Pause the counter's admin account (owner any; a super admin their own admins). Its staff can't sign in, so no top-ups
or cash-outs happen there. Players keep their money and can use another counter or withdraw online.

## Freezing a player

Pause the player's account (owner): sign-in refused, every session ends. **A waiting cash-out code is still payable
at a counter** (the payout doesn't check the player's status yet): pause the counters that could pay it too. There's
no staff route to cancel a player's code (only the player's own); an engineer cancels it the way that route does (the
amount back to cash, a CC- posting), with the owner's decision. The code expires after [N] hours in any case.

## Afterwards

Money already paid out wrongly is recovered offline (the owner's decision); the books record it as a new posting,
never an edit. Call: the counter's super admin, then the owner.
