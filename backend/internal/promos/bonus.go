package promos

import (
	"context"
	"errors"
	"math/big"
	"strings"

	"github.com/jackc/pgx/v5"

	"soussabet/backend/internal/httpx"
	"soussabet/backend/internal/ledger"
	"soussabet/backend/internal/money"
	"soussabet/backend/internal/safer"
	"soussabet/backend/internal/settings"
)

// Deposited gives a credited online deposit its bonus, in the transaction that credits it (spec §5.11): on the
// player's first one, the welcome offer they chose at sign-up; otherwise, or when the welcome gives nothing, the
// deposit's code, if it still may (CodeOffer's rules). An offer without terms (O12) gives nothing; the deposit is
// credited either way, and on a break or self-excluded nothing is granted. Locks the player's row: the caller takes it
// before any wallet.
func Deposited(ctx context.Context, tx pgx.Tx, playerID int64, code *int64, deposit money.Millimes) error {
	q := New(tx)
	welcome, err := q.LockPlayer(ctx, playerID)
	if err != nil {
		return err
	}
	first, err := q.FirstDeposit(ctx, playerID)
	if err != nil {
		return err
	}
	s, err := settings.Get(ctx, tx)
	if err != nil {
		return err
	}
	// No bonus on a break or self-excluded (spec §5.10, as an opt-in): the deposit is credited, the offer isn't.
	if err = safer.Check(ctx, tx, playerID, safer.PromoOptIn, 0); err != nil {
		if _, refused := errors.AsType[httpx.Problem](err); refused {
			return nil
		}
		return err
	}
	if first && welcome != "none" {
		offer, werr := q.WelcomeOffer(ctx, welcome)
		switch {
		case errors.Is(werr, pgx.ErrNoRows): // the offer is disabled
		case werr != nil:
			return werr
		default:
			if granted, gerr := grant(ctx, tx, playerID, offer.ID, offer.Key, s.Promos.Terms, deposit); granted || gerr != nil {
				return gerr
			}
		}
	}
	if code == nil {
		return nil
	}
	offer, err := q.Offer(ctx, *code)
	if err != nil || !offer.Enabled || offer.Kind != "code" {
		return err
	}
	_, err = grant(ctx, tx, playerID, offer.ID, offer.Key, s.Promos.Terms, deposit)
	return err
}

// CodeOffer is the offer of a bonus code typed on Deposit (any case, spaces trimmed), when the player may use it now:
// an enabled code they haven't been granted, while they hold no active grant.
func CodeOffer(ctx context.Context, q DBTX, playerID int64, code string) (int64, bool, error) {
	id, err := New(q).CodeOffer(ctx, CodeOfferParams{Code: strings.TrimSpace(code), PlayerID: playerID})
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, false, nil
	}
	return id, err == nil, err
}

// grant gives the player the offer's bonus for deposit (promotions → bonus, BN-), by its terms: once per player and
// offer, and only while they hold no other active grant. It says whether it gave anything.
func grant(ctx context.Context, tx pgx.Tx, playerID, offerID int64, offerKey string, terms map[string]settings.BonusTerms, deposit money.Millimes) (bool, error) {
	t, ok := terms[offerKey]
	if !ok || deposit < t.MinDepositMillimes {
		return false, nil
	}
	amount := min(t.MaxMillimes, mulDiv(deposit, money.Millimes(t.MatchBP), 10_000))
	q := New(tx)
	free, err := q.CanGrant(ctx, CanGrantParams{PlayerID: playerID, PromotionID: offerID})
	if err != nil || !free || amount <= 0 {
		return false, err
	}
	pw, err := ledger.PlayerWalletsOf(ctx, tx, playerID)
	if err != nil {
		return false, err
	}
	promotions, err := q.PromotionsWallet(ctx)
	if err != nil {
		return false, err
	}
	txn, err := ledger.Post(ctx, tx, ledger.Posting{Kind: ledger.KindBonusGrant, Prefix: ledger.PrefixBN, Meta: map[string]any{"promotion": offerKey},
		Legs: []ledger.Leg{{WalletID: promotions, Amount: -amount}, {WalletID: pw.Bonus, Amount: amount}}})
	if err != nil {
		return false, err
	}
	// shortcut: a wagering multiple of 0 converts on the next stake, not at once; and expires_at stays NULL (nothing
	// expires) until O12 gives terms a length and an expiry job.
	_, err = q.InsertGrant(ctx, InsertGrantParams{PlayerID: playerID, PromotionID: offerID, Amount: int64(amount),
		WageringRequired: int64(amount) * int64(t.WageringX), TxnID: txn.ID})
	return err == nil, err
}

// CountStake counts a stake toward the player's active grant (the user's ruling: the whole stake, cash and bonus),
// once per stake's ledger transaction, and converts the grant once its stakes reach its requirement. Call it in the
// stake's transaction, after posting it.
func CountStake(ctx context.Context, tx pgx.Tx, playerID, stakeTxnID int64, amount money.Millimes) error {
	q := New(tx)
	grantID, err := q.CountStake(ctx, CountStakeParams{StakeTxnID: stakeTxnID, Amount: int64(amount), PlayerID: playerID})
	if errors.Is(err, pgx.ErrNoRows) { // no active grant, or counted already
		return nil
	}
	if err != nil {
		return err
	}
	p, err := q.Progress(ctx, grantID)
	if err != nil || p.Wagered < p.WageringRequired {
		return err
	}
	return convert(ctx, tx, playerID, grantID)
}

// convert closes a grant whose wagering is met: the whole bonus balance becomes cash, debt first (BN-).
func convert(ctx context.Context, tx pgx.Tx, playerID, grantID int64) error {
	pw, err := ledger.PlayerWalletsOf(ctx, tx, playerID)
	if err != nil {
		return err
	}
	bonus, err := ledger.New(tx).LockBalance(ctx, pw.Bonus)
	if err != nil {
		return err
	}
	var closeTxn *int64
	if bonus > 0 {
		legs, err := ledger.CreditPlayerLegs(ctx, tx, pw, money.Millimes(bonus))
		if err != nil {
			return err
		}
		txn, err := ledger.Post(ctx, tx, ledger.Posting{Kind: ledger.KindBonusConversion, Prefix: ledger.PrefixBN,
			Meta: map[string]any{"grant": grantID}, Legs: append(legs, ledger.Leg{WalletID: pw.Bonus, Amount: -money.Millimes(bonus)})})
		if err != nil {
			return err
		}
		closeTxn = &txn.ID
	}
	return New(tx).CloseGrant(ctx, CloseGrantParams{Status: "converted", CloseTxnID: closeTxn, ID: grantID})
}

// Uncount takes stakes given back (a void bet, a casino rollback, a cash-out: the user's rulings) off their active
// grant's progress, in the transaction that gives them back. A grant already converted stays converted.
func Uncount(ctx context.Context, tx pgx.Tx, stakeTxnIDs ...int64) error {
	return New(tx).Uncount(ctx, stakeTxnIDs)
}

// PaybackLegs returns the player side of money stakes bring back (a win, a void, a rollback, a cash-out, a
// correction; the user's M12 ruling), split by what the stakes (their ledger transactions) took from cash and from
// bonus: the bonus part to bonus while the player holds an active grant (to cash once it has converted), the cash part
// to debt first, then cash. paid and due are what the stakes have brought back before and after: each wallet moves by
// its part of due less its part of paid, so corrections end at the split of the latest due. The bonus part is rounded
// down.
func PaybackLegs(ctx context.Context, tx pgx.Tx, playerID int64, pw ledger.PlayerWallets, stakeTxnIDs []int64, paid, due money.Millimes) ([]ledger.Leg, error) {
	q := New(tx)
	share, err := q.StakeShare(ctx, StakeShareParams{TxnIds: stakeTxnIDs, PlayerID: playerID})
	if err != nil {
		return nil, err
	}
	active, err := q.ActiveGrant(ctx, playerID)
	if err != nil {
		return nil, err
	}
	part := func(x money.Millimes) money.Millimes {
		if !active || share.Bonus <= 0 {
			return 0
		}
		return mulDiv(x, money.Millimes(share.Bonus), money.Millimes(share.Cash+share.Bonus))
	}
	bonus := part(due) - part(paid)
	return ledger.ReturnLegs(ctx, tx, pw, due-paid-bonus, bonus)
}

// mulDiv is ⌊a × b ÷ c⌋ for a, b ≥ 0 and c > 0, without overflow; a result past int64 is the int64 maximum.
func mulDiv(a, b, c money.Millimes) money.Millimes {
	v := new(big.Int).Mul(big.NewInt(int64(a)), big.NewInt(int64(b)))
	v.Quo(v, big.NewInt(int64(c)))
	if !v.IsInt64() {
		return money.Millimes(1<<63 - 1)
	}
	return money.Millimes(v.Int64())
}
