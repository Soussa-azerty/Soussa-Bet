package ledger

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/metric"

	"soussabet/backend/internal/money"
	"soussabet/backend/internal/tunis"
)

// Report is what one reconciliation run found (spec §5.3); Clean when it found nothing.
type Report struct {
	Day              string           `json:"day"`
	WalletMismatches []WalletMismatch `json:"walletMismatches"`
	TxnImbalances    []TxnImbalance   `json:"txnImbalances"`
	DayBreaks        []DayBreak       `json:"dayBreaks"`
	Clean            bool             `json:"clean"`
}

// WalletMismatch: the wallet's balance isn't the sum of its entries.
type WalletMismatch struct {
	WalletID int64          `json:"walletId"`
	Balance  money.Millimes `json:"balanceMillimes"`
	Entries  money.Millimes `json:"entriesMillimes"`
}

// TxnImbalance: the transaction's entries sum to Sum, not zero.
type TxnImbalance struct {
	TxnID int64          `json:"txnId"`
	Sum   money.Millimes `json:"sumMillimes"`
}

// DayBreak: on the day, Opening + Moves isn't the wallet's Closing balance.
type DayBreak struct {
	WalletID int64          `json:"walletId"`
	Opening  money.Millimes `json:"openingMillimes"`
	Moves    money.Millimes `json:"movesMillimes"`
	Closing  money.Millimes `json:"closingMillimes"`
}

// Reconcile checks every wallet against its entries, and the Tunis day's transactions and per-wallet opening and
// closing balances. All three read one snapshot, so postings made meanwhile can't look like mismatches. The run is
// recorded in reconciliation_runs and each finding adds to the metric ledger.reconcile.mismatches, which pages.
func Reconcile(ctx context.Context, pool *pgxpool.Pool, day tunis.Day) (Report, error) {
	start, end := tunis.Bounds(day)
	rep := Report{Day: day.String(), WalletMismatches: []WalletMismatch{}, TxnImbalances: []TxnImbalance{}, DayBreaks: []DayBreak{}}
	err := pgx.BeginTxFunc(ctx, pool, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly}, func(tx pgx.Tx) error {
		q := New(tx)
		wallets, err := q.WalletMismatches(ctx)
		if err != nil {
			return err
		}
		for _, w := range wallets {
			rep.WalletMismatches = append(rep.WalletMismatches, WalletMismatch{w.ID, money.Millimes(w.Balance), money.Millimes(w.Entries)})
		}
		txns, err := q.TxnImbalances(ctx, TxnImbalancesParams{DayStart: start, DayEnd: end})
		if err != nil {
			return err
		}
		for _, t := range txns {
			rep.TxnImbalances = append(rep.TxnImbalances, TxnImbalance{t.TxnID, money.Millimes(t.Total)})
		}
		breaks, err := q.DayBreaks(ctx, DayBreaksParams{DayStart: start, DayEnd: end})
		if err != nil {
			return err
		}
		for _, b := range breaks {
			rep.DayBreaks = append(rep.DayBreaks, DayBreak{b.WalletID, money.Millimes(b.Opening), money.Millimes(b.Moves), money.Millimes(b.Closing)})
		}
		return nil
	})
	if err != nil {
		return Report{}, fmt.Errorf("ledger: reconcile %s: %w", day, err)
	}
	found := len(rep.WalletMismatches) + len(rep.TxnImbalances) + len(rep.DayBreaks)
	rep.Clean = found == 0

	body, err := json.Marshal(rep)
	if err != nil {
		return Report{}, fmt.Errorf("ledger: reconcile report: %w", err)
	}
	date := time.Date(day.Year, day.Month, day.Day, 0, 0, 0, 0, time.UTC)
	if err := New(pool).RecordRun(ctx, RecordRunParams{BusinessDate: date, Clean: rep.Clean, Report: body}); err != nil {
		return Report{}, fmt.Errorf("ledger: record reconciliation: %w", err)
	}
	if counter, err := otel.Meter("soussabet/backend/internal/ledger").Int64Counter("ledger.reconcile.mismatches",
		metric.WithUnit("{mismatch}"), metric.WithDescription("Findings of the ledger reconciliation (each one pages)")); err == nil {
		counter.Add(ctx, int64(found))
	}
	return rep, nil
}
