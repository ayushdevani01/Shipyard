package httpapi

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"net/http"
	"regexp"
	"slices"

	"github.com/ayushdevani01/shipyard/src/repo"
	"github.com/ayushdevani01/shipyard/src/service/auth"
)

var defaultAvatarStyles = []string{"lorelei", "notionists-neutral", "croodles-neutral", "lorelei-neutral"}
var extraAvatarStyles = []string{"identicon", "bottts-neutral", "critters", "fun-emoji", "thumbs", "line-face"}
var avatarSeed = regexp.MustCompile("^[0-9a-f]{24}$")

func defaultAvatar(owner string) repo.AvatarPreference {
	digest := sha256.Sum256([]byte("shipyard:avatar:v1:" + owner))
	return repo.AvatarPreference{
		Style: defaultAvatarStyles[int(digest[0])%len(defaultAvatarStyles)],
		Seed:  hex.EncodeToString(digest[1:13]),
	}
}

func validAvatar(avatar repo.AvatarPreference) bool {
	return avatarSeed.MatchString(avatar.Seed) &&
		(slices.Contains(defaultAvatarStyles, avatar.Style) || slices.Contains(extraAvatarStyles, avatar.Style))
}

type profileResponse struct {
	Avatar repo.AvatarPreference `json:"avatar"`
}

func (s *Server) handleProfile(w http.ResponseWriter, r *http.Request) {
	user, ok := auth.UserFromContext(r.Context())
	if !ok || user.Sub == "" {
		writeError(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	if r.Method == http.MethodPut {
		var profile profileResponse
		r.Body = http.MaxBytesReader(w, r.Body, 1024)
		if err := decodeJSON(r, &profile); err != nil || !validAvatar(profile.Avatar) {
			writeError(w, http.StatusBadRequest, "Choose a valid avatar style and seed.")
			return
		}
		if err := s.cfg.Profiles.SetAvatar(r.Context(), user.Sub, profile.Avatar); err != nil {
			writeError(w, http.StatusInternalServerError, "Could not save your avatar.")
			return
		}
		writeJSON(w, http.StatusOK, profile)
		return
	}

	avatar, err := s.cfg.Profiles.GetAvatar(r.Context(), user.Sub)
	if err != nil && !errors.Is(err, repo.ErrNotFound) {
		writeError(w, http.StatusInternalServerError, "Could not load your profile.")
		return
	}
	if !validAvatar(avatar) {
		avatar = defaultAvatar(user.Sub)
	}
	writeJSON(w, http.StatusOK, profileResponse{Avatar: avatar})
}
