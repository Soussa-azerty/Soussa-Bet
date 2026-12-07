// Package cashout holds the counter's money rules (spec §5.6, §5.7): the drawer each counter keeps per Tunis day,
// what a player may withdraw, and cash-out codes. It serves no routes (package counter does), so office can use it
// too.
package cashout

import (
	"context"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5"

	"soussabet/backend/internal/httpx"
	"soussabet/backend/internal/money"
	"soussabet/backend/internal/tunis"
)

// limit is LIMIT_REACHED's details; a struct, not a map, so errors.Is can compare the refusals.
type limit struct {
	Limit string `json:"limit"`
}

// ErrDrawerShort: the day's drawer holds less cash than the payout.
var ErrDrawerShort = httpx.Problem{Status: http.StatusConflict, Code: "LIMIT_REACHED", Message: "There isn't enough cash in the drawer.",
	Details: limit{"DRAWER"}}

// Drawer is a counter's cash for one Tunis day.
type Drawer struct {
	Taken, Paid money.Millimes
}

// InDrawer is what the drawer should hold.
func (d Drawer) InDrawer() money.Millimes { return d.Taken - d.Paid }

// businessDate is at's Tunis day as a date column (23:30 UTC is already tomorrow in Tunis).
func businessDate(at time.Time) time.Time {
	d := tunis.DayOf(at)
	return time.Date(d.Year, d.Month, d.Day, 0, 0, 0, 0, time.UTC)
}

// AddTaken adds cash taken in at the counter (a top-up) to the drawer of at's Tunis day. Callers post the ledger
// first, so every path locks the counter's wallet before its drawer row.
func AddTaken(ctx context.Context, tx pgx.Tx, counterID int64, at time.Time, amount money.Millimes) error {
	return New(tx).AddTaken(ctx, AddTakenParams{CounterID: counterID, BusinessDate: businessDate(at), Taken: int64(amount)})
}

// AddPaid adds cash paid out (a cash-out or a code) to the drawer of at's Tunis day, or answers ErrDrawerShort.
func AddPaid(ctx context.Context, tx pgx.Tx, counterID int64, at time.Time, amount money.Millimes) error {
	n, err := New(tx).AddPaid(ctx, AddPaidParams{CounterID: counterID, BusinessDate: businessDate(at), Amount: int64(amount)})
	if err != nil {
		return err
	}
	if n == 0 {
		return ErrDrawerShort
	}
	return nil
}

// DrawerOn is the counter's drawer for at's Tunis day.
func DrawerOn(ctx context.Context, q DBTX, counterID int64, at time.Time) (Drawer, error) {
	d, err := New(q).Drawer(ctx, DrawerParams{CounterID: counterID, BusinessDate: businessDate(at)})
	return Drawer{Taken: money.Millimes(d.Taken), Paid: money.Millimes(d.Paid)}, err
}
