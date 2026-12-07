package player

import (
	"context"
	"net/http"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"

	"soussabet/backend/internal/audit"
	"soussabet/backend/internal/auth"
	"soussabet/backend/internal/httpx"
	"soussabet/backend/internal/office"
)

// Me is GET /api/me: the signed-in player's own details, opened for them alone.
type Me struct {
	ID            string    `json:"id"`
	Name          string    `json:"name"`
	Mobile        string    `json:"mobile"`
	Email         *string   `json:"email"`
	DOB           *string   `json:"dob"`
	Governorate   *string   `json:"governorate"`
	Address       *string   `json:"address"`
	Language      string    `json:"language"`
	OddsFormat    string    `json:"oddsFormat"`
	Marketing     bool      `json:"marketing"`
	WelcomeOffer  string    `json:"welcomeOffer"`
	DetailsLocked bool      `json:"detailsLocked"` // name and date of birth: corrections at the counter only
	Verified      bool      `json:"verified"`
	Counter       CounterOf `json:"counter"`
}

// CounterOf is the player's counter as their account pages show it.
type CounterOf struct {
	ID           string `json:"id"`
	Name         string `json:"name"`
	Address      string `json:"address"`
	OpeningHours string `json:"openingHours"`
}

func (s *Service) getMe(w http.ResponseWriter, r *http.Request) {
	actor, _ := auth.ActorFrom(r.Context())
	me, _, err := s.me(r.Context(), s.Pool, actor.AccountID)
	if err != nil {
		fail(w, err)
		return
	}
	office.WriteJSON(w, me)
}

// me reads and opens the player's details.
func (s *Service) me(ctx context.Context, q DBTX, playerID int64) (Me, MeRow, error) {
	row, err := New(q).Me(ctx, playerID)
	if err != nil {
		return Me{}, row, err
	}
	m := Me{ID: row.PublicID, Name: row.DisplayName, Governorate: row.Governorate, Language: row.Language, OddsFormat: row.OddsFormat,
		Marketing: row.Marketing, WelcomeOffer: row.WelcomeOffer, DetailsLocked: row.DetailsLockedAt != nil, Verified: row.VerifiedAt != nil,
		Counter: CounterOf{ID: row.CounterID, Name: row.CounterName, Address: row.CounterAddress, OpeningHours: row.CounterHours}}
	mobile, err := s.open(row.MobileEnc, auth.MobileAAD(playerID), &row.KeyID)
	if err != nil {
		return Me{}, row, err
	}
	m.Mobile = *mobile
	if m.Email, err = s.open(row.EmailEnc, office.ContactAAD("email", playerID), &row.KeyID); err != nil {
		return Me{}, row, err
	}
	if m.DOB, err = s.open(row.DobEnc, office.ContactAAD("dob", playerID), &row.KeyID); err != nil {
		return Me{}, row, err
	}
	if m.Address, err = s.open(row.AddressEnc, AddressAAD(playerID), row.AddressKeyID); err != nil {
		return Me{}, row, err
	}
	return m, row, nil
}

// open opens a sealed column; nil when it holds nothing.
func (s *Service) open(sealed, aad []byte, keyID *string) (*string, error) {
	if sealed == nil || keyID == nil {
		return nil, nil
	}
	plain, err := s.Keys.Open(sealed, aad, *keyID)
	if err != nil {
		return nil, err
	}
	v := string(plain)
	return &v, nil
}

// patchMe is PATCH /api/me: the fields a player may change themselves. Anything else (name, date of birth,
// governorate, mobile) is an unknown field, refused (spec §5.8). An absent or null field stays as it is; email ""
// removes the email. The audit row names the changed fields, never their values.
func (s *Service) patchMe(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Email      *string `json:"email"`
		Address    *string `json:"address"`
		Language   *string `json:"language"`
		OddsFormat *string `json:"oddsFormat"`
		Marketing  *bool   `json:"marketing"`
	}
	if !office.ReadJSON(w, r, &in) {
		return
	}
	for _, p := range []*string{in.Email, in.Address} {
		if p != nil {
			*p = strings.TrimSpace(*p)
		}
	}
	ctx := r.Context()
	actor, _ := auth.ActorFrom(ctx)
	id := actor.AccountID
	office.PlainTx(w, r, s.Pool, func(tx pgx.Tx) (int, any, error) {
		switch {
		case in.Email != nil && office.CheckEmail(*in.Email) != nil:
			return 0, nil, invalid("email", "common.validation.email")
		case in.Address != nil && *in.Address == "":
			return 0, nil, invalid("address", "common.validation.required")
		case in.Address != nil && utf8.RuneCountInString(*in.Address) > maxAddress:
			return 0, nil, invalid("address", "common.validation.tooLong")
		case in.Language != nil && !slices.Contains([]string{"en", "fr", "ar"}, *in.Language):
			return 0, nil, invalid("language", "common.validation.required")
		case in.OddsFormat != nil && *in.OddsFormat != "decimal" && *in.OddsFormat != "fractional":
			return 0, nil, invalid("oddsFormat", "common.validation.required")
		}
		q := New(tx)
		if err := q.LockPlayer(ctx, id); err != nil {
			return 0, nil, err
		}
		cur, row, err := s.me(ctx, tx, id)
		if err != nil {
			return 0, nil, err
		}
		var changed []string
		if in.Email != nil && *in.Email != deref(cur.Email) {
			if err = s.reseal(ctx, q, id, cur, *in.Email); err != nil {
				return 0, nil, err
			}
			changed = append(changed, "email")
		}
		if in.Address != nil && *in.Address != deref(cur.Address) {
			sealed, keyID, sealErr := s.Keys.Seal([]byte(*in.Address), AddressAAD(id))
			if sealErr != nil {
				return 0, nil, sealErr
			}
			if err = q.SetAddress(ctx, SetAddressParams{AccountID: id, AddressEnc: sealed, KeyID: &keyID}); err != nil {
				return 0, nil, err
			}
			changed = append(changed, "address")
		}
		choice := SetChoicesParams{AccountID: id, Language: row.Language, OddsFormat: row.OddsFormat, Marketing: row.Marketing}
		if in.Language != nil && *in.Language != choice.Language {
			choice.Language, changed = *in.Language, append(changed, "language")
		}
		if in.OddsFormat != nil && *in.OddsFormat != choice.OddsFormat {
			choice.OddsFormat, changed = *in.OddsFormat, append(changed, "oddsFormat")
		}
		if in.Marketing != nil && *in.Marketing != choice.Marketing {
			choice.Marketing, changed = *in.Marketing, append(changed, "marketing")
		}
		if len(changed) > 0 {
			if err = q.SetChoices(ctx, choice); err != nil {
				return 0, nil, err
			}
			if err = audit.Record(ctx, tx, audit.Entry{ActorID: id, Action: "player.profile", TargetID: &id, IP: httpx.ClientIP(r),
				After: map[string]any{"changed": changed}}); err != nil {
				return 0, nil, err
			}
		}
		out, _, err := s.me(ctx, tx, id)
		return http.StatusOK, out, err
	})
}

// reseal writes a new email (or none): mobile, email and date of birth sealed again under the current key, since
// contacts keeps one key ID for the three.
func (s *Service) reseal(ctx context.Context, q *Queries, id int64, cur Me, email string) error {
	mobile, keyID, err := s.Keys.Seal([]byte(cur.Mobile), auth.MobileAAD(id))
	if err != nil {
		return err
	}
	p := SetContactsParams{AccountID: id, MobileEnc: mobile, KeyID: keyID}
	if email != "" {
		if p.EmailEnc, _, err = s.Keys.Seal([]byte(email), office.ContactAAD("email", id)); err != nil {
			return err
		}
	}
	if cur.DOB != nil {
		if p.DobEnc, _, err = s.Keys.Seal([]byte(*cur.DOB), office.ContactAAD("dob", id)); err != nil {
			return err
		}
	}
	return q.SetContacts(ctx, p)
}

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}
