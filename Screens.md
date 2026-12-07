Handoff for Claude Code

# Bulldog Betting Build Brief

Everything Claude Code needs to turn the design canvas into a working product: where the screens are, how to read them, and the rules the build has to enforce.

**63** screens**52** live layouts**11** original images**4** rolesCurrency **TND**

Design canvas[claude.ai/artifact/GdNkXrFjeBTAYWD7NehsnQ](https://claude.ai/artifact/GdNkXrFjeBTAYWD7NehsnQ)Pages: Player, Owner, Super admin, Admin, UI kit

This brief[claude.ai/artifact/Xjac1obg1Yo6vYn3jvVvPf](https://claude.ai/artifact/Xjac1obg1Yo6vYn3jvVvPf)Paste the prompt below into Claude Code

## 01Paste into Claude Code

Starting prompt

```
Build the [BRAND] sports betting and casino product for Tunisia from my designs.

Brief (read this first): https://claude.ai/artifact/Xjac1obg1Yo6vYn3jvVvPf
Designs (Claude canvas, 63 screens): https://claude.ai/artifact/GdNkXrFjeBTAYWD7NehsnQ

1. Open the brief with the Artifact tool (action "read"). It lists every screen, the roles, the money flow and the rules the build must enforce.
2. From the canvas, read project/canvas.json, then the project/*.dc.html file for each screen you are about to build. Some screens are only an image of my original design: read that image by its asset id (Artifact read with path = the id).
3. Treat the .dc.html files as a visual spec, not code to copy. Rebuild them as real components in this repo's stack. If the repo has no stack yet, propose one and wait for my OK before scaffolding.
4. Enforce the rules in the brief exactly. Where one of my original images disagrees with them (coins, deposit limits, a session timer), the rules win.
5. Work in the build order from the brief, one stage at a time, and show me each stage before starting the next.
6. Ask me about anything under "Open decisions" before you build it. Never invent licence numbers, odds or provider names; keep the [PLACEHOLDERS].
```

Both links are private to your Claude account. A Claude Code session signed in to the same account can open them; anyone else needs them shared first.

## 02Reading the designs

### Where things are

- `project/canvas.json` is the index: every screen's file, title, size and page (role).
- Each screen is one file, `project/<Name>.dc.html`. Read several at once with the Artifact tool: `action "read"`, the canvas URL and `paths`.
- Screens marked *Original image* hold a single picture of my first design. Read the picture with `path` set to its asset id (listed in the tables below).
- Logo: asset `b599afcb87d8198e7db7b4dc5488b645`. Mascot cut-out: asset `c363827703ddbbcdb82daa9a6377be02`.

### How to treat them

- They are mockups: inline styles inside an `<x-dc>` wrapper with a design runtime. Rebuild them as real components; don't ship the files.
- Names, balances and dates are sample data that add up across screens. Use them as seed or test data, not as real records.
- Links between screens show the intended navigation.
- Where an original image disagrees with section 04 (coins, deposit limits, a session timer), section 04 wins.

## 03Roles and money flow

Four roles in one tree. Each level creates the level below it, sends money down, and can take money back from the level directly below. Lower levels can ask the level above for funds; the request shows on the sender's Send screen.

Owner

Adds new TND to the reserve (2-step code). Sends to super admins. Sees the whole network and ledger. Resets any password. Sets cashback, sign-in and counter rules.

→

Super admin

Region, e.g. SA-01 · Tunis North. Creates admins with opening funds. Transfer report, gaming report, game details, ledger.

→

Admin

A shop counter; the shop name is the admin name, e.g. 0142 · Ariana Soghra. Creates players after an in-person ID check. Tops up, pays out, redeems cash-out codes. Transfer and games reports.

→

Player

Bets on sports, casino, live casino and virtuals. Tops up at the counter or deposits online. Withdraws by cash-out code or online.

Every movement carries a reference (TX-, TP-, DP-, WD-, CC-, CB-, RQ-, PW-, SI-) and appears in the ledger of every level above it. Build the ledger so each level's balance reconciles with the transfers in and out of it.

## 04Rules the build must enforce

### Currency

- Every balance, stake, limit and report is in TND. No coins and no conversion rate.
- Player amounts use 2 decimals (1,250.00 TND). Back-office totals use whole dinars (1,232,000 TND).

### Sign-in

- Every role signs in with mobile number and password.
- One device per account at a time, for every role. A second device is refused until the first signs out.
- One IP per device: a new IP on the same device must sign in again.
- The owner can switch the rule to "sign the first device out" (newest sign-in wins after an SMS code). Default is refuse.

### Passwords

- Stored hashed. No one, the owner included, can ever see one.
- The owner can set or reset any account's password, optionally making the user choose their own at next sign-in. A reset signs out the current device and is logged in the ledger.
- Players can't change their own password. They request a reset (mobile number + last 4 digits of their CIN) or ask at their counter.

### Daily cashback

- \[X\]% of the previous day's net losses (stakes minus wins), paid as real money at \[TIME\].
- Counts sports, casino, live casino and virtuals.
- Not paid if the player withdrew in the 24 hours before payout. Requesting a cash-out code counts as a withdrawal.
- Withdraw screens warn before the player confirms. A skipped day shows in transfer history as "Not paid · withdrawal within 24h", 0.00.
- Rate, time, basis and products are owner settings.

### Counters and cash-out codes

- A cash-out code is 6 digits for a fixed amount, valid \[N\] hours, collected at the player's own counter. The amount is held from the withdrawable balance until collected.
- Staff tick an ID check before Pay out unlocks.
- Per-player daily cash-out limit \[AMOUNT\] TND, set by the owner.
- Each counter tracks cash taken, paid out and in drawer.

### Verification

- Four steps: mobile (SMS), personal details, CIN front and back, proof of address.
- Until all four are done, every cash-out needs the CIN shown at the counter.
- Name, date of birth and CIN lock once checked.

### Removed on purpose

- No deposit limits anywhere.
- No session timer.
- Safer gambling keeps: loss limit, reality check reminder, take a break (24 h / 7 d / 30 d), self-exclusion (6 months+), support.

### Live states

Live nowFinishedNot started

Same dots everywhere: sports, in-play, my bets, live casino results and virtuals.

## 05Screens

All 63 screens, by role, in canvas order. "Layout" screens are live HTML you can inspect; "Original image" screens are pictures of my first designs.

Player · mobile16 screens

| Screen | File in the canvas | Size | Source |
| --- | --- | --- | --- |
| Home · Choose your game | `project/Main.dc.html` | 390×844 | Original image `asset 7742268b352b014f1b8c2a4266743ddb` |
| Casino lobby | `project/Casino.dc.html` | 390×844 | Original image `asset ba2a7ca31b5ef15c1d680e0c32b46611` |
| Promotions | `project/Promotions.dc.html` | 390×844 | Original image `asset 34f3c190760861fdd2f395954903abe3` |
| Log in | `project/Login.dc.html` | 390×844 | Original image `asset bfb914103832957d75c122df58dd098b` |
| Create account · Step 1 | `project/Signup.dc.html` | 390×844 | Original image `asset c2af4a52a23c79adcef812b29015bd60` |
| My bets | `project/MyBets.dc.html` | 390×844 | Layout |
| Wallet | `project/Wallet.dc.html` | 390×844 | Original image `asset b14e4f862c84998b6a24d5e6a3fd0898` |
| Withdraw · cashback rule | `project/MobWithdraw.dc.html` | 390×844 | Layout |
| Transfer history | `project/MobTransfers.dc.html` | 390×844 | Layout |
| Game history | `project/MobGameHistory.dc.html` | 390×844 | Layout |
| Account | `project/Account.dc.html` | 390×844 | Layout |
| Safer gambling | `project/MobSafer.dc.html` | 390×844 | Layout |
| Game · Bulldog Bonanza | `project/Game.dc.html` | 390×844 | Layout |
| Sports | `project/MobSports.dc.html` | 390×844 | Layout |
| In-Play | `project/MobInPlay.dc.html` | 390×844 | Layout |
| Live casino | `project/MobLiveCasino.dc.html` | 390×844 | Layout |

Player · desktop24 screens

| Screen | File in the canvas | Size | Source |
| --- | --- | --- | --- |
| Sports | `project/DeskSports.dc.html` | 1440×2271 | Original image `asset 93c4d67267f725045219a1f33aaeaace` |
| In-Play | `project/DeskInPlay.dc.html` | 1440×1650 | Original image `asset bbd5c0da978ba0fa55278b76309aa9a3` |
| Casino lobby | `project/DeskCasino.dc.html` | 1440×1900 | Layout |
| Live casino | `project/DeskLiveCasino.dc.html` | 1440×1700 | Layout |
| Virtuals | `project/DeskVirtuals.dc.html` | 1440×1300 | Layout |
| Promotions | `project/DeskPromotions.dc.html` | 1440×1850 | Layout |
| Log in | `project/DeskLogin.dc.html` | 1440×980 | Original image `asset cf941f4d1996645ecc79f5e5acc6a49f` |
| Log in · signed in on another device | `project/DeskLoginBlocked.dc.html` | 1440×980 | Layout |
| Forgot password | `project/DeskForgot.dc.html` | 1440×980 | Layout |
| Create account · Step 1 | `project/DeskSignup.dc.html` | 1440×1080 | Original image `asset 140a8a9de0d3eb854be9c39a4b70ca3c` |
| Create account · Step 2 | `project/DeskSignup2.dc.html` | 1440×1080 | Layout |
| Create account · Step 3 | `project/DeskSignup3.dc.html` | 1440×1080 | Layout |
| Game · Bulldog Bonanza | `project/DeskGame.dc.html` | 1440×1300 | Layout |
| My bets | `project/DeskMyBets.dc.html` | 1440×1100 | Layout |
| Wallet · Deposit | `project/DeskWallet.dc.html` | 1440×1250 | Layout |
| Wallet · Withdraw (cashback rule) | `project/DeskWithdraw.dc.html` | 1440×1250 | Layout |
| Wallet · Cash-out code | `project/DeskCashoutCode.dc.html` | 1440×1100 | Layout |
| Transfer history | `project/DeskTransfers.dc.html` | 1440×1250 | Layout |
| Game history | `project/DeskGameHistory.dc.html` | 1440×1250 | Layout |
| Personal details | `project/DeskPersonal.dc.html` | 1440×1100 | Layout |
| Verification | `project/DeskVerification.dc.html` | 1440×1100 | Layout |
| Security · one device | `project/DeskSecurity.dc.html` | 1440×1100 | Layout |
| Notifications | `project/DeskNotifications.dc.html` | 1440×1100 | Layout |
| Safer gambling | `project/DeskSafer.dc.html` | 1440×1050 | Layout |

Owner7 screens

| Screen | File in the canvas | Size | Source |
| --- | --- | --- | --- |
| Owner · Overview | `project/BackOwner.dc.html` | 1440×1250 | Layout |
| Owner · Add funds | `project/BackOwnerAddFunds.dc.html` | 1440×1250 | Layout |
| Owner · Send funds | `project/BackOwnerSend.dc.html` | 1440×1250 | Layout |
| Owner · Network | `project/BackOwnerNetwork.dc.html` | 1440×1250 | Layout |
| Owner · Accounts & passwords | `project/BackOwnerAccounts.dc.html` | 1440×1250 | Layout |
| Owner · Ledger | `project/BackOwnerLedger.dc.html` | 1440×1250 | Layout |
| Owner · Settings | `project/BackOwnerSettings.dc.html` | 1440×1250 | Layout |

Super admin8 screens

| Screen | File in the canvas | Size | Source |
| --- | --- | --- | --- |
| Super admin · Overview | `project/BackSuperAdmin.dc.html` | 1440×1250 | Layout |
| Super admin · Send funds | `project/BackSASend.dc.html` | 1440×1250 | Layout |
| Super admin · Admins | `project/BackSAAdmins.dc.html` | 1440×1250 | Layout |
| Super admin · Create admin | `project/BackSACreateAdmin.dc.html` | 1440×1250 | Layout |
| Super admin · Transfer report | `project/BackSATransfers.dc.html` | 1440×1250 | Layout |
| Super admin · Gaming report | `project/BackSAGaming.dc.html` | 1440×1250 | Layout |
| Super admin · Game details | `project/BackSAGameDetail.dc.html` | 1440×1250 | Layout |
| Super admin · Ledger | `project/BackSALedger.dc.html` | 1440×1250 | Layout |

Admin (shop counter)7 screens

| Screen | File in the canvas | Size | Source |
| --- | --- | --- | --- |
| Admin · Counter · Top up | `project/BackShop.dc.html` | 1440×1250 | Layout |
| Admin · Counter · Cash out | `project/BackAdminCashOut.dc.html` | 1440×1250 | Layout |
| Admin · Counter · Cash-out code | `project/BackAdminCode.dc.html` | 1440×1250 | Layout |
| Admin · Create player | `project/BackAdminCreateUser.dc.html` | 1440×1250 | Layout |
| Admin · Players | `project/BackAdminPlayers.dc.html` | 1440×1250 | Layout |
| Admin · Transfer report | `project/BackAdminTransfers.dc.html` | 1440×1250 | Layout |
| Admin · Games report | `project/BackAdminGames.dc.html` | 1440×1250 | Layout |

UI kit1 screens

| Screen | File in the canvas | Size | Source |
| --- | --- | --- | --- |
| UI kit · shared by every role | `project/UIKit.dc.html` | 1280×1040 | Original image `asset 310f2af390e03be5c9b38bb898f81db0` |

## 06Design tokens

**Red**`#d91f26`

**Red deep**`#b8181e`

**Red light · links**`#ff5a5f`

**Header black**`#050506`

**Ground**`#0b0b0d`

**Surface**`#141417`

**Surface 2**`#1c1c20`

**Border**`#27272a · #3f3f46`

**Muted text**`#a1a1aa`

**Text**`#f4f4f5`

**Green**`#22c55e · #4ade80`

**Warning tint**`#2a0c0e / #7a1a1f`

### Type

- **Big Shoulders** 900, uppercase, for headings and big numbers.
- **Barlow** 400–800 for everything else.
- Both from Google Fonts.

### Shapes and sizes

- Radius: 10–14 px controls, 18–26 px cards, pills for chips.
- Touch targets 44 px or more. Mobile frame 390×844; desktop and back office 1440 wide, fluid.
- Red diagonal stripes for hero cards; the mascot sits bottom-right.

## 07Placeholders and open decisions

### Keep these placeholders until I fill them

`[BRAND]``[X]%``[TIME]``[N] hours``[AMOUNT]``[PLAYER ID]``[LICENCE NUMBER & REGULATOR]``[CASHBACK TERMS]``[Provider]``[Dealer name]``[Mobile provider]``[0000]``[COUNTER ADDRESS]``[OPENING HOURS]``[EXPIRY]``[Jackpot amount]`

### Ask me before building

- Tech stack, hosting, and whether mobile is responsive web or a native app.
- Licence, regulator and the responsible-gambling rules they require.
- Odds feed, casino, live-casino and virtuals providers; payment and SMS providers.
- Which admin a player who signs up online belongs to.
- Whether cancelling a cash-out code brings back that day's cashback.
- Whether the reality-check reminder counts as the session timer I removed.
- The verification deadline (31 Oct on the screens is a placeholder).
- Languages: English, French and Arabic appear in settings; Arabic needs right-to-left layouts.

### Not designed yet

- Owner creating a super admin.
- Game pages other than Bulldog Bonanza.
- Sports event page and the full bet slip on mobile.
- Cash-out code screen on mobile.
- Terms, Privacy and Help centre.

## 08Build order

1. **Data model and ledger.** Account tree (owner, super admins, admins, players), balances, transfers with references, reconciliation.
2. **Sign-in.** Mobile + password, one device and one IP per account, owner password resets.
3. **Back office.** Owner, super admin and admin screens: funds up and down the tree, the counter, reports.
4. **Player account.** Sign-up, wallet, deposits, withdrawals and cash-out codes, transfer and game history, account pages.
5. **Cashback job.** Daily calculation with the 24-hour withdrawal rule.
6. **Betting and casino.** Sports, in-play, casino, live casino and virtuals, once providers are chosen.
7. **Mobile layouts.** The 16 mobile screens.