package office

import (
	"context"
	"errors"
	"net/http"
	"net/mail"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"soussabet/backend/internal/accounts"
	"soussabet/backend/internal/audit"
	"soussabet/backend/internal/auth"
	"soussabet/backend/internal/cashout"
	"soussabet/backend/internal/crypto"
	"soussabet/backend/internal/httpx"
	"soussabet/backend/internal/money"
	"soussabet/backend/internal/tunis"
)

const (
	minPassword = 8
	maxName     = 80
	adultAge    = 18
)

// newAccount is one account to open under the actor, with the money it starts with (opening funds for a super
// admin or admin, a first top-up for a player). No ID number is taken (spec §5.8: no CIN).
type newAccount struct {
	role     accounts.Role
	name     string
	mobile   string
	password string
	funds    money.Millimes
	profile  InsertProfileParams // nil fields stay NULL; a player has none
	dob      string              // players: YYYY-MM-DD
	email    string              // players, optional
}

// createSuperAdmin is POST /api/office/super-admins (owner).
func (s *Service) createSuperAdmin(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Name                 string         `json:"name"`
		Region               string         `json:"region"`
		Mobile               string         `json:"mobile"`
		Password             string         `json:"password"`
		OpeningFundsMillimes money.Millimes `json:"openingFundsMillimes"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	s.create(w, r, newAccount{role: accounts.SuperAdmin, name: in.Name, mobile: in.Mobile, password: in.Password,
		funds: in.OpeningFundsMillimes, profile: InsertProfileParams{Region: text(in.Region)}},
		field{"region", in.Region})
}

// createAdmin is POST /api/office/admins (super admin): a counter, with its shop details.
func (s *Service) createAdmin(w http.ResponseWriter, r *http.Request) {
	var in struct {
		AdminName            string         `json:"adminName"`
		Address              string         `json:"address"`
		Governorate          string         `json:"governorate"`
		ManagerName          string         `json:"managerName"`
		Mobile               string         `json:"mobile"`
		Password             string         `json:"password"`
		OpeningFundsMillimes money.Millimes `json:"openingFundsMillimes"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	s.create(w, r, newAccount{role: accounts.Admin, name: in.AdminName, mobile: in.Mobile, password: in.Password,
		funds: in.OpeningFundsMillimes, profile: InsertProfileParams{Governorate: text(in.Governorate),
			ManagerName: text(in.ManagerName), ShopAddress: text(in.Address)}},
		field{"address", in.Address}, field{"governorate", in.Governorate}, field{"managerName", in.ManagerName})
}

// createPlayer is POST /api/office/players (admin): a player registered at the counter, 18 or older.
func (s *Service) createPlayer(w http.ResponseWriter, r *http.Request) {
	var in struct {
		FullName           string         `json:"fullName"`
		DOB                string         `json:"dob"`
		Mobile             string         `json:"mobile"`
		Email              string         `json:"email"`
		Password           string         `json:"password"`
		FirstTopUpMillimes money.Millimes `json:"firstTopUpMillimes"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	s.create(w, r, newAccount{role: accounts.Player, name: in.FullName, mobile: in.Mobile, password: in.Password,
		funds: in.FirstTopUpMillimes, dob: in.DOB, email: in.Email})
}

type field struct{ name, value string }

func text(s string) *string {
	if s = strings.TrimSpace(s); s == "" {
		return nil
	}
	return &s
}

func required(f field) error {
	switch v := strings.TrimSpace(f.value); {
	case v == "":
		return invalid(f.name, "common.validation.required")
	case utf8.RuneCountInString(v) > maxName*2: // addresses run longer than names
		return invalid(f.name, "common.validation.tooLong")
	}
	return nil
}

// adultOn reports whether someone born on dob is adultAge or older on today (a February 29 birthday comes of age
// on March 1).
func adultOn(dob time.Time, today tunis.Day) bool {
	return !dob.AddDate(adultAge, 0, 0).After(time.Date(today.Year, today.Month, today.Day, 0, 0, 0, 0, time.UTC))
}

// ParseDOB reads a player's date of birth (YYYY-MM-DD) and checks they are 18 or older on today. The error's text
// is the form's error key. Online sign-up (package player) checks the same way.
func ParseDOB(s string, today tunis.Day) (time.Time, error) {
	dob, err := time.Parse(time.DateOnly, s)
	if err != nil || dob.Year() < 1900 {
		return dob, errors.New("common.validation.dob")
	}
	if !adultOn(dob, today) {
		return dob, errors.New("common.validation.underage")
	}
	return dob, nil
}

// CheckEmail accepts "" (no email) or one plain address; the error's text is the form's error key.
func CheckEmail(s string) error {
	if s == "" {
		return nil
	}
	if a, err := mail.ParseAddress(s); err != nil || a.Address != s || len(s) > 254 {
		return errors.New("common.validation.email")
	}
	return nil
}

// ContactAAD binds a player's sealed date of birth or email ("dob", "email") to the account (contacts.<field>_enc).
func ContactAAD(field string, accountID int64) []byte {
	return []byte("contacts." + field + ":" + strconv.FormatInt(accountID, 10))
}

// SealDetails writes a player's sealed date of birth and email (optional), next to the mobile auth.SetLogin wrote.
func SealDetails(ctx context.Context, tx pgx.Tx, keys *crypto.Keyring, accountID int64, dob time.Time, email string) error {
	dobEnc, _, err := keys.Seal([]byte(dob.Format(time.DateOnly)), ContactAAD("dob", accountID))
	if err != nil {
		return err
	}
	var emailEnc []byte
	if email != "" {
		if emailEnc, _, err = keys.Seal([]byte(email), ContactAAD("email", accountID)); err != nil {
			return err
		}
	}
	return New(tx).SetContactDetails(ctx, SetContactDetailsParams{AccountID: accountID, EmailEnc: emailEnc, DobEnc: dobEnc})
}

func (n newAccount) validate() (e164 string, dob time.Time, err error) {
	nameField := map[accounts.Role]string{accounts.SuperAdmin: "name", accounts.Admin: "adminName", accounts.Player: "fullName"}[n.role]
	if err = required(field{nameField, n.name}); err != nil {
		return "", dob, err
	}
	if utf8.RuneCountInString(strings.TrimSpace(n.name)) > maxName {
		return "", dob, invalid(nameField, "common.validation.tooLong")
	}
	if e164, err = crypto.NormalizeMobile(n.mobile); err != nil {
		return "", dob, invalid("mobile", "common.validation.mobile")
	}
	if utf8.RuneCountInString(n.password) < minPassword {
		return "", dob, invalid("password", "common.validation.passwordShort")
	}
	if n.funds < 0 {
		if n.role == accounts.Player {
			return "", dob, invalid("firstTopUpMillimes", "common.validation.amount")
		}
		return "", dob, invalid("openingFundsMillimes", "common.validation.amount")
	}
	if n.role == accounts.Player {
		if dob, err = ParseDOB(n.dob, tunis.DayOf(time.Now())); err != nil {
			return "", dob, invalid("dob", err.Error())
		}
		if err = CheckEmail(n.email); err != nil {
			return "", dob, invalid("email", err.Error())
		}
	}
	return e164, dob, nil
}

func (s *Service) create(w http.ResponseWriter, r *http.Request, n newAccount, extra ...field) {
	ctx := r.Context()
	actor, _ := auth.ActorFrom(ctx)
	s.inTx(w, r, func(tx pgx.Tx) (int, any, error) {
		for _, f := range extra {
			if err := required(f); err != nil {
				return 0, nil, err
			}
		}
		e164, dob, err := n.validate()
		if err != nil {
			return 0, nil, err
		}
		acct, err := accounts.Create(ctx, tx, accounts.CreateInput{ParentID: actor.AccountID, Role: n.role,
			DisplayName: strings.TrimSpace(n.name), CreatedBy: actor.AccountID})
		if err != nil {
			return 0, nil, err
		}
		// The starting password is one staff read out, so the new account picks its own at first sign-in.
		if err = s.Auth.SetLogin(ctx, tx, acct.ID, e164, n.password, true); err != nil {
			if pgErr := (*pgconn.PgError)(nil); errors.As(err, &pgErr) && pgErr.Code == "23505" && pgErr.ConstraintName == "contacts_mobile_bidx_key" {
				return 0, nil, invalid("mobile", "common.validation.mobileTaken")
			}
			return 0, nil, err
		}
		if err = s.details(ctx, tx, acct.ID, n, dob); err != nil {
			return 0, nil, err
		}
		out := map[string]any{"id": acct.PublicID}
		if n.funds > 0 {
			m := movement{actorID: actor.AccountID, ip: httpx.ClientIP(r), child: acct.PublicID, amount: n.funds, action: "transfer.send", meta: map[string]any{"opening": true}}
			if n.role == accounts.Player {
				m.topUp, m.action = true, "counter.top_up"
			}
			txn, moveErr := move(ctx, tx, m)
			if moveErr != nil {
				return 0, nil, moveErr
			}
			if m.topUp { // cash taken at the desk: today's drawer counts it (spec §5.6)
				if err = cashout.AddTaken(ctx, tx, actor.AccountID, txn.CreatedAt, n.funds); err != nil {
					return 0, nil, err
				}
			}
			out["ref"] = txn.Ref
		}
		own, err := New(tx).OwnWallet(ctx, actor.AccountID)
		if err != nil {
			return 0, nil, err
		}
		out["balanceMillimes"] = own.Balance
		if err := audit.Record(ctx, tx, audit.Entry{ActorID: actor.AccountID, Action: "account.create", TargetID: &acct.ID, IP: httpx.ClientIP(r),
			After: map[string]any{"id": acct.PublicID, "role": n.role, "name": acct.DisplayName, "fundsMillimes": n.funds}}); err != nil {
			return 0, nil, err
		}
		return http.StatusCreated, out, nil
	})
}

// details writes what the role keeps beside the login: a profile for staff, a sealed date of birth and email for
// a player (accounts.Create already gave it its players row).
func (s *Service) details(ctx context.Context, tx pgx.Tx, accountID int64, n newAccount, dob time.Time) error {
	q := New(tx)
	if n.role != accounts.Player {
		n.profile.AccountID = accountID
		return q.InsertProfile(ctx, n.profile)
	}
	return SealDetails(ctx, tx, s.Keys, accountID, dob, n.email)
}
