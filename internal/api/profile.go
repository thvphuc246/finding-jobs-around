package api

import (
	"log/slog"
	"net/http"
	"time"

	"github.com/thvphuc246/finding-jobs-around/internal/requirements"
	"github.com/thvphuc246/finding-jobs-around/internal/skills"
	"github.com/thvphuc246/finding-jobs-around/internal/store"
)

type Profile struct {
	Field  string   `json:"field"`
	Level  string   `json:"level"`
	Skills []string `json:"skills"`
}

type ProfileResponse struct {
	Profile *Profile `json:"profile"`
	Skills  []string `json:"skills"`
}

type profileBody struct {
	Field  string   `json:"field"`
	Level  string   `json:"level"`
	Skills []string `json:"skills"`
}

func getProfile(db *store.Store, now func() time.Time) http.HandlerFunc {
	return noStore(func(w http.ResponseWriter, r *http.Request) {
		user, _, ok := currentUser(r, db, now)
		if !ok {
			writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "not logged in"})
			return
		}
		found, err := db.Profile(r.Context(), user.ID)
		if err != nil {
			slog.Error("load profile", "user_id", user.ID, "error", err)
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "failed to load profile"})
			return
		}
		var profile *Profile
		if found != nil {
			profileSkills := found.Skills
			if profileSkills == nil {
				profileSkills = []string{}
			}
			profile = &Profile{Field: found.Field, Level: found.Level, Skills: profileSkills}
		}
		writeJSON(w, http.StatusOK, ProfileResponse{Profile: profile, Skills: skills.Names()})
	})
}

func putProfile(db *store.Store, now func() time.Time) http.HandlerFunc {
	return noStore(func(w http.ResponseWriter, r *http.Request) {
		user, _, ok := currentUser(r, db, now)
		if !ok {
			writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "not logged in"})
			return
		}
		var body profileBody
		if !decodeJSON(w, r, &body) {
			return
		}
		profile, message := validateProfile(body)
		if message != "" {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": message})
			return
		}
		if err := db.SaveProfile(r.Context(), user.ID, profile, now()); err != nil {
			slog.Error("save profile", "user_id", user.ID, "error", err)
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "failed to save profile"})
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})
}

func deleteProfile(db *store.Store, now func() time.Time) http.HandlerFunc {
	return noStore(func(w http.ResponseWriter, r *http.Request) {
		user, _, ok := currentUser(r, db, now)
		if !ok {
			writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "not logged in"})
			return
		}
		if !decodeJSON(w, r, &struct{}{}) {
			return
		}
		if err := db.DeleteProfile(r.Context(), user.ID); err != nil {
			slog.Error("delete profile", "user_id", user.ID, "error", err)
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "failed to delete profile"})
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})
}

func validateProfile(body profileBody) (store.Profile, string) {
	if !containsString(requirements.ProfileFields(), body.Field) {
		return store.Profile{}, "Choose a field from the list."
	}
	if !containsString(requirements.ProfileLevels(), body.Level) {
		return store.Profile{}, "Choose a level from the list."
	}
	allowedSkills := skills.Names()
	allowed := make(map[string]bool, len(allowedSkills))
	for _, name := range allowedSkills {
		allowed[name] = true
	}
	picked := make([]string, 0, len(body.Skills))
	seen := make(map[string]bool, len(body.Skills))
	for _, name := range body.Skills {
		if !allowed[name] {
			return store.Profile{}, "Pick skills from the list."
		}
		if seen[name] {
			continue
		}
		seen[name] = true
		picked = append(picked, name)
	}
	if len(picked) == 0 {
		return store.Profile{}, "Pick at least one skill."
	}
	return store.Profile{Field: body.Field, Level: body.Level, Skills: picked}, ""
}

func containsString(items []string, want string) bool {
	for _, item := range items {
		if item == want {
			return true
		}
	}
	return false
}
