package player

import (
	"net/http"
	"regexp"

	"soussabet/backend/internal/auth"
	"soussabet/backend/internal/office"
)

// slugShape is a game's slug (the games table arrives with M10, so any well-formed slug is accepted).
var slugShape = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)

// favourites is GET /api/me/favourites: the games the player starred, newest first.
func (s *Service) favourites(w http.ResponseWriter, r *http.Request) {
	actor, _ := auth.ActorFrom(r.Context())
	slugs, err := New(s.Pool).Favourites(r.Context(), actor.AccountID)
	if err != nil {
		fail(w, err)
		return
	}
	if slugs == nil {
		slugs = []string{}
	}
	office.WriteJSON(w, map[string]any{"slugs": slugs})
}

// favourite is PUT and DELETE /api/me/favourites/{slug}: star or unstar a game; doing it twice changes nothing.
func (s *Service) favourite(add bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		slug := r.PathValue("slug")
		if len(slug) > 80 || !slugShape.MatchString(slug) {
			fail(w, invalid("slug", "common.validation.required"))
			return
		}
		ctx := r.Context()
		actor, _ := auth.ActorFrom(ctx)
		q := New(s.Pool)
		var err error
		if add {
			err = q.AddFavourite(ctx, AddFavouriteParams{PlayerID: actor.AccountID, Slug: slug})
		} else {
			err = q.RemoveFavourite(ctx, RemoveFavouriteParams{PlayerID: actor.AccountID, Slug: slug})
		}
		if err != nil {
			fail(w, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}
}
