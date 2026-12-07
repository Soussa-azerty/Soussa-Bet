package office

import (
	"context"
	"errors"
	"net/http"
	"net/netip"
	"strings"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"

	"soussabet/backend/internal/audit"
	"soussabet/backend/internal/auth"
	"soussabet/backend/internal/httpx"
	"soussabet/backend/internal/ledger"
	"soussabet/backend/internal/money"
)

const maxNote = 200 // characters

// Send moves amount from the actor's own wallet to anyone below them (spec 2026-11-28 §1b): a super admin's or
// admin's balance, a player's cash, TX-, audited as transfer.send. Anyone outside the actor's subtree answers 404.
func Send(ctx context.Context, tx pgx.Tx, actorID int64, ip netip.Addr, toID string, amount money.Millimes, note string) (ledger.Txn, error) {
	return move(ctx, tx, movement{actorID: actorID, ip: ip, child: toID, below: true, amount: amount, action: "transfer.send", meta: map[string]any{"note": note}})
}

// TakeBack moves amount from a direct child's balance back to the actor's own wallet, TX-, audited as
// transfer.take_back.
func TakeBack(ctx context.Context, tx pgx.Tx, actorID int64, ip netip.Addr, fromID string, amount money.Millimes) (ledger.Txn, error) {
	return move(ctx, tx, movement{actorID: actorID, ip: ip, child: fromID, amount: amount, back: true, action: "transfer.take_back"})
}

type movement struct {
	actorID int64
	ip      netip.Addr
	child   string // public ID of a direct child (or of anyone below, with below)
	below   bool   // child may be anywhere in the actor's subtree
	amount  money.Millimes
	back    bool // child → actor
	action  string
	meta    map[string]any
	topUp   bool // a counter's top-up to a player's cash (TP-) instead of a transfer (TX-)
}

func move(ctx context.Context, tx pgx.Tx, m movement) (ledger.Txn, error) {
	if m.amount <= 0 {
		return ledger.Txn{}, invalid("amountMillimes", "common.validation.amount")
	}
	q := New(tx)
	own, err := q.OwnWallet(ctx, m.actorID)
	if err != nil {
		return ledger.Txn{}, err
	}
	var child ChildRow
	if m.below {
		var b RecipientBelowRow
		b, err = q.RecipientBelow(ctx, RecipientBelowParams{PublicID: m.child, ActorID: m.actorID})
		child = ChildRow(b)
	} else {
		child, err = q.Child(ctx, ChildParams{PublicID: m.child, ParentID: m.actorID})
	}
	if errors.Is(err, pgx.ErrNoRows) {
		return ledger.Txn{}, errNotFound
	} else if err != nil {
		return ledger.Txn{}, err
	}
	kind, prefix, toChild := ledger.KindTransfer, ledger.PrefixTX, m.amount
	switch {
	case m.back:
		kind, toChild = ledger.KindTakeBack, -m.amount
	case m.topUp:
		kind, prefix = ledger.KindTopUp, ledger.PrefixTP
	}
	txn, err := ledger.Post(ctx, tx, ledger.Posting{Kind: kind, Prefix: prefix, InitiatorID: m.actorID, Meta: m.meta,
		Legs: []ledger.Leg{{WalletID: own.ID, Amount: -toChild}, {WalletID: child.WalletID, Amount: toChild}}})
	var short ledger.InsufficientFundsError
	if errors.As(err, &short) {
		who := own.PublicID
		if short.WalletID == child.WalletID {
			who = child.PublicID
		}
		return ledger.Txn{}, problem{http.StatusConflict, "INSUFFICIENT_FUNDS", "There isn't enough money on this balance.", map[string]string{"wallet": who}}
	} else if err != nil {
		return ledger.Txn{}, err
	}
	after := map[string]any{"ref": txn.Ref, "amountMillimes": m.amount}
	for k, v := range m.meta {
		after[k] = v
	}
	return txn, audit.Record(ctx, tx, audit.Entry{ActorID: m.actorID, Action: m.action, TargetID: &child.ID, IP: m.ip, After: after})
}

// moved is a money route's answer: the reference and the actor's balance after it.
func moved(ctx context.Context, tx pgx.Tx, actorID int64, txn ledger.Txn) (int, any, error) {
	own, err := New(tx).OwnWallet(ctx, actorID)
	if err != nil {
		return 0, nil, err
	}
	return http.StatusCreated, map[string]any{"ref": txn.Ref, "balanceMillimes": own.Balance}, nil
}

// send is POST /api/office/transfers.
func (s *Service) send(w http.ResponseWriter, r *http.Request) {
	var in struct {
		ToID           string         `json:"toId"`
		AmountMillimes money.Millimes `json:"amountMillimes"`
		Note           string         `json:"note"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	actor, _ := auth.ActorFrom(r.Context())
	s.inTx(w, r, func(tx pgx.Tx) (int, any, error) {
		if utf8.RuneCountInString(in.Note) > maxNote {
			return 0, nil, invalid("note", "common.validation.tooLong")
		}
		txn, err := Send(r.Context(), tx, actor.AccountID, httpx.ClientIP(r), in.ToID, in.AmountMillimes, in.Note)
		if err != nil {
			return 0, nil, err
		}
		return moved(r.Context(), tx, actor.AccountID, txn)
	})
}

// takeBack is POST /api/office/transfers/take-back.
func (s *Service) takeBack(w http.ResponseWriter, r *http.Request) {
	var in struct {
		FromID         string         `json:"fromId"`
		AmountMillimes money.Millimes `json:"amountMillimes"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	actor, _ := auth.ActorFrom(r.Context())
	s.inTx(w, r, func(tx pgx.Tx) (int, any, error) {
		txn, err := TakeBack(r.Context(), tx, actor.AccountID, httpx.ClientIP(r), in.FromID, in.AmountMillimes)
		if err != nil {
			return 0, nil, err
		}
		return moved(r.Context(), tx, actor.AccountID, txn)
	})
}

// sendContext is GET /api/office/send-context: the actor's balance, the accounts directly below with theirs, and
// the open funds requests from them (spec §4: requests show on the sender's Send screen).
func (s *Service) sendContext(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	actor, _ := auth.ActorFrom(ctx)
	q := New(s.Pool)
	own, err := q.OwnWallet(ctx, actor.AccountID)
	if err != nil {
		internal(w, err)
		return
	}
	children, err := q.Children(ctx, actor.AccountID)
	if err != nil {
		internal(w, err)
		return
	}
	open, err := q.OpenRequestsTo(ctx, actor.AccountID)
	if err != nil {
		internal(w, err)
		return
	}
	type recipient struct {
		ID              string `json:"id"`
		Name            string `json:"name"`
		Status          string `json:"status"`
		BalanceMillimes int64  `json:"balanceMillimes"`
	}
	type request struct {
		Ref            string `json:"ref"`
		FromID         string `json:"fromId"`
		FromName       string `json:"fromName"`
		AmountMillimes int64  `json:"amountMillimes"`
		Note           string `json:"note"`
		CreatedAt      string `json:"createdAt"`
	}
	recipients, requests := make([]recipient, 0, len(children)), make([]request, 0, len(open))
	for _, c := range children {
		recipients = append(recipients, recipient{c.PublicID, c.DisplayName, c.Status, c.Balance})
	}
	for _, o := range open {
		requests = append(requests, request{o.Ref, o.FromID, o.FromName, o.Amount, o.Note, o.CreatedAt.UTC().Format(timeFormat)})
	}
	writeJSON(w, map[string]any{"balanceMillimes": own.Balance, "recipients": recipients, "requests": requests})
}

// recipients is GET /api/office/recipients?q=: the Send screen's search over everyone below the actor (spec
// 2026-11-28 §1b), at most 20, nearest level first; q is 2 to 40 characters, matched literally.
func (s *Service) recipients(w http.ResponseWriter, r *http.Request) {
	q := strings.TrimSpace(r.URL.Query().Get("q"))
	if n := utf8.RuneCountInString(q); n < 2 || n > 40 {
		reply(w, 0, nil, invalid("q", "common.validation.range"))
		return
	}
	actor, _ := auth.ActorFrom(r.Context())
	rows, err := New(s.Pool).Recipients(r.Context(), RecipientsParams{ActorID: actor.AccountID, Q: q})
	if err != nil {
		internal(w, err)
		return
	}
	type recipient struct {
		ID              string `json:"id"`
		Name            string `json:"name"`
		Role            string `json:"role"`
		Status          string `json:"status"`
		BalanceMillimes int64  `json:"balanceMillimes"`
	}
	list := make([]recipient, 0, len(rows))
	for _, x := range rows {
		list = append(list, recipient{x.PublicID, x.DisplayName, x.Role, x.Status, x.Balance})
	}
	writeJSON(w, map[string]any{"recipients": list})
}
