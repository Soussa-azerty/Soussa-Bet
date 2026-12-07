package ledger

// Kind says what a ledger transaction is; reports and the ledger screens filter on it. Each task that moves money
// adds its kinds here.
type Kind string

const (
	KindReserveAddition Kind = "reserve_addition" // the owner adds new TND to the reserve (mint → reserve), TX-
	KindTransfer        Kind = "transfer"         // between back-office levels, TX-
	KindTakeBack        Kind = "take_back"        // a level takes money back from the level directly below, TX-
	KindTopUp           Kind = "top_up"           // cash in at a counter, TP-
	// Withdrawals (cashback counts withdrawal and code_request as withdrawals, spec §5.9).
	KindWithdrawal  Kind = "withdrawal"   // cash out, WD-; meta.channel: counter (confirmed by SMS code) or online
	KindCodeRequest Kind = "code_request" // a cash-out code puts cash on hold, CC- (the code's ref)
	KindCodePayout  Kind = "code_payout"  // a counter pays a code: hold → the counter's float, CC-
	KindCodeRelease Kind = "code_release" // a code cancelled or expired: hold → cash, CC-
	// Play (safer gambling's loss limit and cashback count stakes − wins on the player's cash and bonus, spec §5.9,
	// §5.10). Sports (M11) and casino (M10) post them; meta.product says which.
	KindStake Kind = "stake" // a bet placed or a casino debit: the player's cash or bonus → house
	KindWin   Kind = "win"   // a win, or a stake given back (void, rollback): house → the player's cash or bonus
	// The daily cashback: promotions → the player's debt first, then cash, CB- (meta.businessDate: the day paid for).
	KindCashback Kind = "cashback"
	// Online payments (spec §5.14). A deposit credited from a verified webhook: gateway → the player's debt first, then
	// cash, under the deposit's own DP-. An online withdrawal's request is KindWithdrawal (meta.channel online, cash →
	// hold, so cashback counts it); then its payout (hold → gateway) or its release (hold → cash), WD-, meta.payment.
	KindDeposit           Kind = "deposit"
	KindWithdrawalPaid    Kind = "withdrawal_paid"
	KindWithdrawalRelease Kind = "withdrawal_release"
	// Bonus money (M12, BN-), neither stake nor win, so the loss limit, cashback and the reports leave it out: a grant
	// (promotions → the player's bonus) and a conversion once its wagering is met (the whole bonus → debt first, then
	// cash).
	KindBonusGrant      Kind = "bonus_grant"
	KindBonusConversion Kind = "bonus_conversion"
	// A weekly casino jackpot tier won on a stake (casino extras, piece 3): house → the player's debt first, then cash,
	// GR- (meta.product jackpot, tier, drop; no game). Not a game win: the loss limit and cashback leave it out.
	KindJackpotWin Kind = "jackpot_win"
)
