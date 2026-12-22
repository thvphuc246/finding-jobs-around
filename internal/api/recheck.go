package api

import (
	"errors"
	"log/slog"
	"math"
	"net/http"
	"strconv"
	"time"

	"github.com/thvphuc246/finding-jobs-around/internal/feeds"
	"github.com/thvphuc246/finding-jobs-around/internal/store"
)

const (
	recheckCooldown     = time.Hour
	recheckGlobalLimit  = 20
	recheckGlobalWindow = time.Minute
)

func recheck(db *store.Store, feedClient *feeds.Client, now func() time.Time) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
		if err != nil {
			writeJSON(w, http.StatusNotFound, map[string]string{"error": "company not found"})
			return
		}

		at := now()
		careersURL, source, err := db.ClaimFeedRecheck(r.Context(), id, at, recheckCooldown, recheckGlobalLimit, recheckGlobalWindow)
		if errors.Is(err, store.ErrNotRecheckable) {
			writeJSON(w, http.StatusNotFound, map[string]string{"error": "company cannot be rechecked"})
			return
		}
		var cooldown *store.CooldownError
		if errors.As(err, &cooldown) {
			seconds := int(math.Ceil(cooldown.RetryAt.Sub(at).Seconds()))
			if seconds < 0 {
				seconds = 0
			}
			w.Header().Set("Retry-After", strconv.Itoa(seconds))
			writeJSON(w, http.StatusTooManyRequests, map[string]string{"error": "checked recently"})
			return
		}
		if err != nil {
			slog.Error("claim feed recheck", "company_id", id, "error", err)
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "failed to recheck company"})
			return
		}

		kind, feedURL, found, err := feeds.Discover(r.Context(), feedClient, careersURL)
		if err != nil {
			slog.Warn("feed discovery failed", "company_id", id, "careers_url", careersURL, "error", err)
			if markErr := db.MarkCareersUnreachable(r.Context(), id, at); markErr != nil {
				slog.Error("mark careers unreachable", "company_id", id, "error", markErr)
			}
			writeJSON(w, http.StatusBadGateway, map[string]string{"error": "careers page could not be read"})
			return
		}

		var feed *string
		kindName := ""
		if found {
			feed = &feedURL
			kindName = string(kind)
		}
		if err := db.SaveFeedDiscovery(r.Context(), id, kindName, feed, careersURL, at); err != nil {
			slog.Error("save feed discovery", "company_id", id, "error", err)
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "failed to save recheck"})
			return
		}

		if found {
			jobs, err := feedClient.Fetch(r.Context(), kind, feedURL)
			if err != nil {
				slog.Warn("feed fetch failed", "company_id", id, "feed", feedURL, "error", err)
				writeJSON(w, http.StatusBadGateway, map[string]string{"error": "careers page could not be read"})
				return
			}
			if _, err := db.SaveJobs(r.Context(), id, jobs, at); err != nil {
				slog.Error("save jobs", "company_id", id, "error", err)
				writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "failed to save jobs"})
				return
			}
		}

		data, err := db.MapData(r.Context(), source)
		if err != nil {
			slog.Error("load map locations", "error", err)
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "failed to load locations"})
			return
		}
		locations := make([]Location, 0)
		for _, location := range build(data, at) {
			if location.CompanyID == id {
				locations = append(locations, location)
			}
		}
		writeJSON(w, http.StatusOK, Response{Locations: locations})
	}
}
