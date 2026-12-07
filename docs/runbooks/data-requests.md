# Personal data requests (M13 Task 13.5)

A player (or an authority) asks for a copy of their data, a correction, or deletion. Which rights apply and by when is
set by Tunisian data-protection law and the licence (O1, O2): the owner confirms with counsel before launch
[DATA REQUEST DEADLINE]. There's no self-service export or deletion route yet; these steps are manual.

## What we hold

Account and profile (name in plain text; mobile, email, date of birth and address encrypted with a blind index for
the mobile), sessions and devices (with IPs), the ledger (every money movement, kept for good: the ledger is
append-only), bets and casino rounds, cash-out codes, payments, proof-of-address files (R2 `review/<id>`; retention
not set yet, O1), SMS sent (`sms_messages`, the text cleared once sent), safer-gambling settings, staff actions about
the player (`audit_log`).

## Steps

1. Check who's asking: the player in person at their counter, or through [SUPPORT CHANNEL] confirmed by an SMS to the
   account's mobile. Never act on a phone call or an email alone.
2. Log it: date, player ID, what was asked, the deadline, who handles it.
3. **Copy:** an engineer exports the player's rows (decrypting through the app's keyring, never by copying keys
   off the servers) into one file, encrypted for the player or handed over at the counter. The owner checks it
   before it leaves.
4. **Correction:** details are locked once checked (verification), and no route changes them afterwards: an engineer
   corrects them with the owner's approval, noted in the request log.
5. **Deletion:** money records are kept (what the law and the licence require for gambling and anti-money-laundering
   records, O1); what can be erased is erased or overwritten with the owner's approval; the account is closed.
6. Answer the player, keep the log.

Call: the owner decides every request; an engineer does the export or the erasure.
