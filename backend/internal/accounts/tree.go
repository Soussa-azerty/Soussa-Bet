package accounts

import "fmt"

// Role is an account's level in the tree.
type Role string

const (
	Owner      Role = "owner"
	SuperAdmin Role = "super_admin"
	Admin      Role = "admin" // a shop counter
	Player     Role = "player"
)

// parentRole: each level is created by the level directly above it (spec §4).
var parentRole = map[Role]Role{SuperAdmin: Owner, Admin: SuperAdmin, Player: Admin}

// walletKinds: the wallets an account of each role gets when it's created (spec §5.3).
var walletKinds = map[Role][]string{
	Owner:      {"reserve"},
	SuperAdmin: {"balance"},
	Admin:      {"balance"},
	Player:     {"cash", "bonus", "hold", "debt"},
}

// publicSeq names the sequence that numbers each role's public IDs.
var publicSeq = map[Role]string{SuperAdmin: "public_id_super_admin", Admin: "public_id_admin", Player: "public_id_player"}

// publicID formats n the way the designs show it: SA-01, 0142 (the shop code), P-104233.
func publicID(r Role, n int64) string {
	switch r {
	case SuperAdmin:
		return fmt.Sprintf("SA-%02d", n)
	case Admin:
		return fmt.Sprintf("%04d", n)
	default:
		return fmt.Sprintf("P-%06d", n)
	}
}
