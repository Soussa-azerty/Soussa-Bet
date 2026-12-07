// Package fake is the game aggregator used until O4 picks a real one (dev and tests): its catalog is the frontend's
// sample games, launches go to a dev page, and its wallet callbacks are HMAC-signed like a real aggregator's. Tests
// send any callback they like through Callback (a duplicate debit, a rollback before its debit, a credit for an
// unknown round); Err and Delay script an outage or a slow aggregator (spec §12).
package fake

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"soussabet/backend/internal/casino"
	"soussabet/backend/internal/money"
)

// Header carries the signature: "t=<unix seconds>,v1=<hex HMAC-SHA256 of t + "." + raw body>".
const Header = "Fake-Signature"

const maxSkew = 60 * time.Second

// Fake is the aggregator. Secret signs its callbacks and Now is its clock. Err, when set, is what Catalog, Launch
// and SetRTP answer (the aggregator is down); Delay makes them wait first (or until ctx ends). NoRTP: no game's RTP
// can be changed; live tables' never can (their rules fix it).
type Fake struct {
	Secret []byte
	Now    func() time.Time
	Err    error
	Delay  time.Duration
	NoRTP  bool

	mu  sync.Mutex
	rtp map[string]int // game ID → the variant SetRTP chose
}

const provider = "[Provider]"

var catalog = []casino.Game{
	tag("hot", slot("bulldog-bonanza", "Bulldog Bonanza", casino.KindSlots, "")), tag("new", slot("red-cap-riches", "Red Cap Riches", casino.KindSlots, "")),
	tag("hot", slot("crash-kennel", "Crash Kennel", casino.KindCrash, "")), tag("jackpot", slot("mega-bone", "Mega Bone", casino.KindJackpot, "")),
	slot("european-roulette", "European Roulette", casino.KindTable, "roulette"), slot("bone-collector", "Bone Collector", casino.KindSlots, ""),
	tag("new", slot("rocket-pup", "Rocket Pup", casino.KindCrash, "")), slot("classic-blackjack", "Classic Blackjack", casino.KindTable, "blackjack"),
	slot("lucky-bandana", "Lucky Bandana", casino.KindSlots, ""), tag("jackpot", slot("red-vault", "Red Vault", casino.KindJackpot, "")),
	tag("new", slot("plinko-drop", "Plinko Drop", casino.KindCrash, "")), slot("casino-holdem", "Casino Hold'em", casino.KindTable, "poker"),
	slot("street-fortune", "Street Fortune", casino.KindSlots, ""), slot("sevens-kennel", "Sevens Kennel", casino.KindSlots, ""),
	live("red-roulette-live", "Red Roulette Live", "roulette", 500, 2_000_000), live("bulldog-roulette", "Bulldog Roulette", "roulette", 1_000, 2_000_000),
	live("lightning-roulette", "Lightning Roulette", "roulette", 500, 1_000_000), live("blackjack-red-cap", "Blackjack Red Cap", "blackjack", 5_000, 1_500_000),
	live("blackjack-vip", "Blackjack VIP", "blackjack", 50_000, 10_000_000), live("speed-baccarat", "Speed Baccarat", "baccarat", 2_000, 3_000_000),
	live("wheel-of-bones", "Wheel of Bones", "gameShows", 500, 500_000), live("bone-drop", "Bone Drop", "gameShows", 500, 250_000),
	live("pack-poker", "Pack Poker", "poker", 2_000, 1_000_000),
}

func slot(slug, title, kind, category string) casino.Game {
	return casino.Game{ID: "fake-" + slug, Slug: slug, Title: title, Provider: provider, Kind: kind, Category: category,
		RTPVariants: []int{9_200, 9_400, 9_600}, RTPBP: 9_600}
}

// tag gives a game the lobby badge the frontend's sample shows; hot and new ones are featured on Home.
func tag(badge string, g casino.Game) casino.Game {
	g.Badge, g.Featured = badge, badge == "hot" || badge == "new"
	return g
}

func live(slug, title, category string, minM, maxM money.Millimes) casino.Game {
	return casino.Game{ID: "fake-" + slug, Slug: slug, Title: title, Provider: provider, Kind: casino.KindLive, Category: category,
		RTPVariants: []int{9_730}, RTPBP: 9_730, MinMillimes: minM, MaxMillimes: maxM}
}

func (f *Fake) wait(ctx context.Context) error {
	if f.Delay > 0 {
		select {
		case <-time.After(f.Delay):
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	return f.Err
}

// Catalog is the sample games, with the RTP variants SetRTP chose.
func (f *Fake) Catalog(ctx context.Context) ([]casino.Game, error) {
	if err := f.wait(ctx); err != nil {
		return nil, err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	games := make([]casino.Game, len(catalog))
	for i, g := range catalog {
		g.RTPVariants = slices.Clone(g.RTPVariants)
		if v, ok := f.rtp[g.ID]; ok {
			g.RTPBP = v
		}
		games[i] = g
	}
	return games, nil
}

// Launch sends the player to the dev game page, which plays with the launch token (none in demo).
func (f *Fake) Launch(ctx context.Context, in casino.LaunchRequest) (string, error) {
	if err := f.wait(ctx); err != nil {
		return "", err
	}
	if find(in.GameID) == nil || (in.Mode == casino.ModeReal) == (in.Token == "") {
		return "", fmt.Errorf("fake: launch %+v: unknown game, or a token in the wrong mode", in)
	}
	q := url.Values{"mode": {in.Mode}, "lang": {in.Language}, "return": {in.ReturnURL}}
	if in.Token != "" {
		q.Set("token", in.Token)
	}
	return "/api/dev/games/" + url.PathEscape(in.GameID) + "?" + q.Encode(), nil
}

// SetRTP chooses a certified variant of a game's RTP.
func (f *Fake) SetRTP(ctx context.Context, gameID string, rtpBP int) error {
	if err := f.wait(ctx); err != nil {
		return err
	}
	g := find(gameID)
	switch {
	case g == nil:
		return fmt.Errorf("fake: unknown game %q", gameID)
	case f.NoRTP || g.Kind == casino.KindLive:
		return casino.ErrUnsupported
	case !slices.Contains(g.RTPVariants, rtpBP):
		return fmt.Errorf("fake: %d isn't a certified RTP of %s", rtpBP, gameID)
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.rtp == nil {
		f.rtp = map[string]int{}
	}
	f.rtp[gameID] = rtpBP
	return nil
}

func find(gameID string) *casino.Game {
	i := slices.IndexFunc(catalog, func(g casino.Game) bool { return g.ID == gameID })
	if i < 0 {
		return nil
	}
	return &catalog[i]
}

type wire struct {
	Op       string    `json:"op"`
	Token    string    `json:"token"`
	TxnID    string    `json:"txnId,omitempty"`
	RefTxnID string    `json:"refTxnId,omitempty"`
	RoundID  string    `json:"roundId,omitempty"`
	GameID   string    `json:"gameId,omitempty"`
	Amount   int64     `json:"amountMillimes,omitempty"`
	Cashed   int       `json:"cashedOutCenti,omitempty"`
	Crashed  int       `json:"crashedCenti,omitempty"`
	At       time.Time `json:"at"`
}

func (f *Fake) sign(t int64, body []byte) []byte {
	m := hmac.New(sha256.New, f.Secret)
	m.Write([]byte(strconv.FormatInt(t, 10) + "."))
	m.Write(body)
	return m.Sum(nil)
}

// ParseCallback checks the signature and its time first, then reads the callback strictly.
func (f *Fake) ParseCallback(r *http.Request, body []byte) (casino.Callback, error) {
	var t int64
	var sig []byte
	for part := range strings.SplitSeq(r.Header.Get(Header), ",") {
		k, v, _ := strings.Cut(part, "=")
		switch k {
		case "t":
			t, _ = strconv.ParseInt(v, 10, 64)
		case "v1":
			sig, _ = hex.DecodeString(v)
		}
	}
	if t == 0 || !hmac.Equal(sig, f.sign(t, body)) {
		return casino.Callback{}, casino.ErrBadSignature
	}
	if d := f.Now().Sub(time.Unix(t, 0)); d > maxSkew || d < -maxSkew {
		return casino.Callback{}, casino.ErrBadSignature
	}
	var w wire
	dec := json.NewDecoder(bytes.NewReader(body))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&w); err != nil {
		return casino.Callback{}, fmt.Errorf("fake: callback: %w", err)
	}
	ok := w.Token != "" && w.Amount >= 0 && w.Cashed >= 0 && w.Crashed >= 0
	switch w.Op {
	case casino.OpAuthenticate, casino.OpBalance:
	case casino.OpDebit:
		ok = ok && w.TxnID != "" && w.RoundID != "" && w.Amount > 0
	case casino.OpCredit: // a lost round closes with a credit of 0
		ok = ok && w.TxnID != "" && w.RoundID != ""
	case casino.OpRollback:
		ok = ok && w.TxnID != "" && w.RefTxnID != ""
	default:
		ok = false
	}
	if !ok {
		return casino.Callback{}, fmt.Errorf("fake: callback %q %q is incomplete", w.Op, w.TxnID)
	}
	return casino.Callback{Op: w.Op, Token: w.Token, TxnID: w.TxnID, RefTxnID: w.RefTxnID, RoundID: w.RoundID, GameID: w.GameID,
		Amount: money.Millimes(w.Amount), CashedOutCenti: w.Cashed, CrashedCenti: w.Crashed, At: w.At.UTC()}, nil
}

// Callback is the wallet call the fake sends for c, signed at signedAt.
func (f *Fake) Callback(c casino.Callback, signedAt time.Time) *http.Request {
	body, _ := json.Marshal(wire{Op: c.Op, Token: c.Token, TxnID: c.TxnID, RefTxnID: c.RefTxnID, RoundID: c.RoundID, GameID: c.GameID,
		Amount: int64(c.Amount), Cashed: c.CashedOutCenti, Crashed: c.CrashedCenti, At: c.At.UTC()})
	r, _ := http.NewRequest(http.MethodPost, "/hooks/casino/fake/"+c.Op, bytes.NewReader(body))
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set(Header, fmt.Sprintf("t=%d,v1=%x", signedAt.Unix(), f.sign(signedAt.Unix(), body)))
	return r
}
