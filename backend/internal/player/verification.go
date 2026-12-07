package player

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
	"uuid"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"soussabet/backend/internal/accounts"
	"soussabet/backend/internal/audit"
	"soussabet/backend/internal/auth"
	"soussabet/backend/internal/httpx"
	"soussabet/backend/internal/office"
	"soussabet/backend/internal/storage"
)

// Proof of address (verification step 3, spec §5.8, §10.3): an image or PDF of at most 10 MB, PUT by the browser
// straight to the bucket under verif/<player public ID>/<uuid>.<ext>. The upload check copies it to review/<id>,
// which the player's URL can't write (it stays valid for 10 minutes), and checks that copy; a reviewer (the owner,
// O7's default) reads only the copy. A refused file moves to rejected/<id>.
const (
	maxUpload = 10 << 20
	uploadTTL = 10 * time.Minute
	reviewTTL = 5 * time.Minute
	maxReason = 200
	// UploadsPerHour is how many upload URLs a player gets an hour: each is a file the bucket may store until the
	// verif/ rule deletes it (1 day), and a wrong file or two plus retries fit well inside it.
	UploadsPerHour = 10
)

var (
	extensions = map[string]string{"image/jpeg": "jpg", "image/png": "png", "application/pdf": "pdf"}
	types      = map[string]string{"jpg": "image/jpeg", "png": "image/png", "pdf": "application/pdf"}
	magic      = map[string][]byte{"image/jpeg": {0xFF, 0xD8, 0xFF}, "image/png": []byte("\x89PNG\r\n\x1a\n"), "application/pdf": []byte("%PDF-")}
	keyShape   = regexp.MustCompile(`^verif/([^/]+)/[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}\.(jpg|png|pdf)$`)

	errNoStorage = httpx.Problem{Status: http.StatusServiceUnavailable, Code: "PROVIDER_UNAVAILABLE", Message: "Uploads aren't available right now."}
	errOpen      = httpx.Problem{Status: http.StatusConflict, Code: "CONFLICT", Message: "A proof of address is already waiting for review.",
		Details: map[string]string{"reason": "DOCUMENT_OPEN"}}
	errVerified = httpx.Problem{Status: http.StatusConflict, Code: "CONFLICT", Message: "This account is already verified.",
		Details: map[string]string{"reason": "VERIFIED"}}
	errNotInReview = httpx.Problem{Status: http.StatusConflict, Code: "CONFLICT", Message: "This document isn't waiting for review.",
		Details: map[string]string{"reason": "NOT_IN_REVIEW"}}
	errNotFound = httpx.Problem{Status: http.StatusNotFound, Code: "NOT_FOUND", Message: "Not found."}
)

// Step is one verification step (mobile, details, proofOfAddress); Status is todo, checking, in_review, done or
// rejected (with the reason).
type Step struct {
	Key    string  `json:"key"`
	Status string  `json:"status"`
	Reason *string `json:"reason,omitempty"`
}

// State is GET /api/me/verification.
type State struct {
	Steps    [3]Step `json:"steps"`
	Complete bool    `json:"complete"`
}

// VerificationState is where the player's verification stands at now. The mobile was proven at sign-up (or given
// at the counter, where the player stood); details are done once checked; proof of address once approved.
func VerificationState(ctx context.Context, q DBTX, playerID int64) (State, error) {
	v, err := New(q).VerificationOf(ctx, playerID)
	if err != nil {
		return State{}, err
	}
	details := "todo"
	if v.DetailsLockedAt != nil {
		details = "done"
	}
	proof := map[string]string{"": "todo", "checking": "checking", "in_review": "in_review", "approved": "done", "rejected": "rejected"}[v.DocumentStatus]
	st := State{Complete: v.VerifiedAt != nil,
		Steps: [3]Step{{Key: "mobile", Status: "done"}, {Key: "details", Status: details}, {Key: "proofOfAddress", Status: proof}}}
	if proof == "rejected" {
		st.Steps[2].Reason = v.DocumentReason
	}
	return st, nil
}

func (s *Service) getVerification(w http.ResponseWriter, r *http.Request) {
	actor, _ := auth.ActorFrom(r.Context())
	st, err := VerificationState(r.Context(), s.Pool, actor.AccountID)
	if err != nil {
		fail(w, err)
		return
	}
	office.WriteJSON(w, st)
}

// uploadURL is POST /api/me/verification/proof-of-address/upload-url {contentType, sizeBytes}.
func (s *Service) uploadURL(w http.ResponseWriter, r *http.Request) {
	var in struct {
		ContentType string `json:"contentType"`
		SizeBytes   int64  `json:"sizeBytes"`
	}
	if !office.ReadJSON(w, r, &in) {
		return
	}
	ext, ok := extensions[in.ContentType]
	switch {
	case s.Store == nil:
		fail(w, errNoStorage)
		return
	case !ok:
		fail(w, invalid("contentType", "account.verification.fileType"))
		return
	case in.SizeBytes <= 0 || in.SizeBytes > maxUpload:
		fail(w, invalid("sizeBytes", "account.verification.fileSize"))
		return
	}
	ctx := r.Context()
	actor, _ := auth.ActorFrom(ctx)
	if !s.allow(w, r, "upload:p:"+strconv.FormatInt(actor.AccountID, 10), UploadsPerHour) {
		return
	}
	a, err := accounts.Get(ctx, s.Pool, actor.AccountID)
	if err != nil {
		fail(w, err)
		return
	}
	key := "verif/" + a.PublicID + "/" + uuid.NewV4().String() + "." + ext
	url, err := s.Store.PresignPut(ctx, key, in.ContentType, in.SizeBytes, uploadTTL)
	if err != nil {
		fail(w, err)
		return
	}
	office.WriteJSON(w, map[string]any{"url": url, "objectKey": key, "expiresAt": s.Now().Add(uploadTTL).UTC()})
}

// submit is POST /api/me/verification/proof-of-address {objectKey}: a key from the player's own folder starts the
// check (202). One open document at a time; none once verified.
func (s *Service) submit(w http.ResponseWriter, r *http.Request) {
	var in struct {
		ObjectKey string `json:"objectKey"`
	}
	if !office.ReadJSON(w, r, &in) {
		return
	}
	if s.Store == nil {
		fail(w, errNoStorage)
		return
	}
	ctx := r.Context()
	actor, _ := auth.ActorFrom(ctx)
	office.PlainTx(w, r, s.Pool, func(tx pgx.Tx) (int, any, error) {
		a, err := accounts.Get(ctx, tx, actor.AccountID)
		if err != nil {
			return 0, nil, err
		}
		m := keyShape.FindStringSubmatch(in.ObjectKey)
		if m == nil || m[1] != a.PublicID {
			return 0, nil, errNotFound // another player's key looks like no key at all
		}
		q := New(tx)
		if err = q.LockPlayer(ctx, a.ID); err != nil {
			return 0, nil, err
		}
		st, err := VerificationState(ctx, tx, a.ID)
		switch {
		case err != nil:
			return 0, nil, err
		case st.Complete:
			return 0, nil, errVerified
		case st.Steps[2].Status == "checking" || st.Steps[2].Status == "in_review":
			return 0, nil, errOpen
		}
		if err = q.InsertDocument(ctx, InsertDocumentParams{PlayerID: a.ID, ObjectKey: in.ObjectKey, ContentType: types[m[2]]}); err != nil {
			if pgErr := (*pgconn.PgError)(nil); errors.As(err, &pgErr) && pgErr.Code == "23505" {
				return 0, nil, errOpen // the same key twice
			}
			return 0, nil, err
		}
		st, err = VerificationState(ctx, tx, a.ID)
		return http.StatusAccepted, st, err
	})
}

// CheckUploads checks every upload waiting (the worker runs it; in dev the api does, with the fake bucket): the
// file is copied where the player can't write, then that copy's size and first bytes must match its type. A file
// that fails is rejected with a reason the player sees, and moved to rejected/.
func CheckUploads(ctx context.Context, pool *pgxpool.Pool, store storage.Store, now time.Time) error {
	docs, err := New(pool).Checking(ctx)
	if err != nil {
		return err
	}
	for _, d := range docs {
		review := fmt.Sprintf("review/%d", d.ID)
		reason, err := checkFile(ctx, store, d.ObjectKey, review, d.ContentType)
		if err != nil {
			return err
		}
		err = pgx.BeginTxFunc(ctx, pool, pgx.TxOptions{}, func(tx pgx.Tx) error {
			if reason == "" {
				return New(tx).ToReview(ctx, d.ID)
			}
			return reject(ctx, tx, d.ID, d.PlayerID, reason, nil, now)
		})
		if err != nil {
			return err
		}
		if err = store.Delete(ctx, d.ObjectKey); err != nil {
			return err
		}
		if reason != "" {
			if err = moveRejected(ctx, store, d.ID); err != nil {
				return err
			}
		}
	}
	return nil
}

// checkFile copies key to review and checks the copy; the reason (an error key the player's page translates) is
// "" when the file passes.
func checkFile(ctx context.Context, store storage.Store, key, review, contentType string) (string, error) {
	err := store.Copy(ctx, key, review)
	if errors.Is(err, storage.ErrNotFound) {
		return "account.verification.fileMissing", nil
	}
	if err != nil {
		return "", err
	}
	size, head, err := store.Peek(ctx, review, 8)
	switch {
	case err != nil:
		return "", err
	case size <= 0 || size > maxUpload:
		return "account.verification.fileSize", nil
	case !bytes.HasPrefix(head, magic[contentType]):
		return "account.verification.fileType", nil
	}
	return "", nil
}

// reject refuses document id with reason (shown to the player) and tells the player in the app.
func reject(ctx context.Context, tx pgx.Tx, id, playerID int64, reason string, reviewer *int64, now time.Time) error {
	q := New(tx)
	if err := q.RejectDocument(ctx, RejectDocumentParams{ID: id, Reason: &reason, ReviewedBy: reviewer, ReviewedAt: &now}); err != nil {
		return err
	}
	data, err := json.Marshal(map[string]string{"reason": reason})
	if err != nil {
		return err
	}
	return q.InsertNotification(ctx, InsertNotificationParams{PlayerID: playerID, Topic: "security", Template: "verification_rejected", Data: data})
}

// moveRejected moves review/<id> to rejected/<id>. No review copy is fine: the check found no file, or an earlier
// reject moved it before its transaction failed (deciding again must still work).
func moveRejected(ctx context.Context, store storage.Store, id int64) error {
	from := fmt.Sprintf("review/%d", id)
	if err := store.Copy(ctx, from, fmt.Sprintf("rejected/%d", id)); err != nil {
		if errors.Is(err, storage.ErrNotFound) {
			return nil
		}
		return err
	}
	return store.Delete(ctx, from)
}

// queue is GET /api/office/verifications?status= (in_review by default): the documents to review, each in review
// with a 5-minute link to its checked copy.
func (s *Service) queue(w http.ResponseWriter, r *http.Request) {
	status := r.URL.Query().Get("status")
	if status == "" {
		status = "in_review"
	}
	switch {
	case status != "checking" && status != "in_review" && status != "approved" && status != "rejected":
		fail(w, invalid("status", "common.validation.status"))
		return
	case s.Store == nil:
		fail(w, errNoStorage)
		return
	}
	ctx := r.Context()
	rows, err := New(s.Pool).Queue(ctx, status)
	if err != nil {
		fail(w, err)
		return
	}
	items := make([]map[string]any, 0, len(rows))
	for _, d := range rows {
		url := ""
		if d.Status == "in_review" {
			if url, err = s.Store.PresignGet(ctx, fmt.Sprintf("review/%d", d.ID), reviewTTL); err != nil {
				fail(w, err)
				return
			}
		}
		items = append(items, map[string]any{"id": strconv.FormatInt(d.ID, 10), "contentType": d.ContentType, "status": d.Status,
			"submittedAt": d.SubmittedAt.UTC(), "url": url, "player": map[string]string{"id": d.PublicID, "name": d.DisplayName, "counter": d.CounterID}})
	}
	office.WriteJSON(w, map[string]any{"items": items})
}

// decide is POST /api/office/verifications/{id}/approve and …/reject {reason}: the reviewer's decision on a
// document in review, audited. Approving completes the player's verification.
func (s *Service) decide(approve bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Reason string `json:"reason"`
		}
		if !approve && !office.ReadJSON(w, r, &in) {
			return
		}
		in.Reason = strings.TrimSpace(in.Reason)
		id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
		if err != nil {
			fail(w, errNotFound)
			return
		}
		if s.Store == nil {
			fail(w, errNoStorage)
			return
		}
		ctx := r.Context()
		actor, _ := auth.ActorFrom(ctx)
		office.PlainTx(w, r, s.Pool, func(tx pgx.Tx) (int, any, error) {
			switch {
			case !approve && in.Reason == "":
				return 0, nil, invalid("reason", "common.validation.required")
			case utf8.RuneCountInString(in.Reason) > maxReason:
				return 0, nil, invalid("reason", "common.validation.tooLong")
			}
			q := New(tx)
			d, err := q.LockDocument(ctx, id)
			if errors.Is(err, pgx.ErrNoRows) {
				return 0, nil, errNotFound
			}
			if err != nil {
				return 0, nil, err
			}
			if d.Status != "in_review" {
				return 0, nil, errNotInReview
			}
			now, action, status := s.Now(), "verification.approve", "approved"
			if approve {
				if err = q.Approve(ctx, ApproveParams{ID: id, ReviewedBy: &actor.AccountID, ReviewedAt: &now}); err == nil {
					err = q.Verified(ctx, VerifiedParams{AccountID: d.PlayerID, VerifiedAt: &now})
				}
			} else {
				action, status = "verification.reject", "rejected"
				if err = reject(ctx, tx, id, d.PlayerID, in.Reason, &actor.AccountID, now); err == nil {
					err = moveRejected(ctx, s.Store, id)
				}
			}
			if err != nil {
				return 0, nil, err
			}
			if err = audit.Record(ctx, tx, audit.Entry{ActorID: actor.AccountID, Action: action, TargetID: &d.PlayerID, IP: httpx.ClientIP(r),
				After: map[string]any{"document": id, "reason": in.Reason}}); err != nil {
				return 0, nil, err
			}
			return http.StatusOK, map[string]string{"id": strconv.FormatInt(id, 10), "status": status}, nil
		})
	}
}
