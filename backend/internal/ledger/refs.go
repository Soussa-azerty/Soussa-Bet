package ledger

// Reference prefixes (spec §5.2). Each has its own sequence, so references read TX-90412, TP-55821, …
const (
	PrefixTX = "TX-" // transfer between back-office levels
	PrefixTP = "TP-" // counter top-up
	PrefixDP = "DP-" // online deposit
	PrefixWD = "WD-" // withdrawal
	PrefixCC = "CC-" // cash-out code
	PrefixCB = "CB-" // daily cashback
	PrefixRQ = "RQ-" // funds request
	PrefixPW = "PW-" // password reset
	PrefixSI = "SI-" // sign-in event
	PrefixBT = "BT-" // sports bet
	PrefixGR = "GR-" // casino money (a game round keeps the aggregator's round ID in meta)
	PrefixBN = "BN-" // bonus money: a grant, a conversion (migration 0013)
)

// refSeq is the allowlist that maps a prefix to its sequence (migration 0002).
var refSeq = map[string]string{
	PrefixTX: "ref_tx", PrefixTP: "ref_tp", PrefixDP: "ref_dp", PrefixWD: "ref_wd", PrefixCC: "ref_cc",
	PrefixCB: "ref_cb", PrefixRQ: "ref_rq", PrefixPW: "ref_pw", PrefixSI: "ref_si", PrefixBT: "ref_bt", PrefixGR: "ref_gr",
	PrefixBN: "ref_bn",
}
