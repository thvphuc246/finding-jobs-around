package api

import (
	"log/slog"
	"net/http"
	"time"

	"github.com/thvphuc246/finding-jobs-around/internal/store"
)

type Notification struct {
	JobID       int64     `json:"jobId"`
	Title       string    `json:"title"`
	URL         string    `json:"url"`
	CompanyName string    `json:"companyName"`
	Source      string    `json:"source"`
	LocationID  int64     `json:"locationId"`
	FirstSeenAt time.Time `json:"firstSeenAt"`
	Seen        bool      `json:"seen"`
}

type NotificationsResponse struct {
	Notifications []Notification `json:"notifications"`
}

func listNotifications(db *store.Store, now func() time.Time) http.HandlerFunc {
	return noStore(func(w http.ResponseWriter, r *http.Request) {
		user, _, ok := currentUser(r, db, now)
		if !ok {
			writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "not logged in"})
			return
		}

		notifications, err := db.Notifications(r.Context(), user.ID, now().Add(-newWindow))
		if err != nil {
			slog.Error("list notifications", "user_id", user.ID, "error", err)
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "failed to load notifications"})
			return
		}

		result := make([]Notification, 0, len(notifications))
		for _, notification := range notifications {
			result = append(result, Notification{
				JobID:       notification.JobID,
				Title:       notification.Title,
				URL:         notification.URL,
				CompanyName: notification.CompanyName,
				Source:      notification.Source,
				LocationID:  notification.LocationID,
				FirstSeenAt: notification.FirstSeenAt,
				Seen:        notification.Seen,
			})
		}
		writeJSON(w, http.StatusOK, NotificationsResponse{Notifications: result})
	})
}

func markNotificationsSeen(db *store.Store, now func() time.Time) http.HandlerFunc {
	return noStore(func(w http.ResponseWriter, r *http.Request) {
		user, _, ok := currentUser(r, db, now)
		if !ok {
			writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "not logged in"})
			return
		}

		var body struct {
			JobIDs []int64 `json:"jobIds"`
		}
		if !decodeJSON(w, r, &body) {
			return
		}
		if len(body.JobIDs) == 0 {
			w.WriteHeader(http.StatusNoContent)
			return
		}

		if err := db.MarkJobsSeen(r.Context(), user.ID, body.JobIDs, now()); err != nil {
			slog.Error("mark notifications seen", "user_id", user.ID, "error", err)
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "failed to save seen jobs"})
			return
		}

		w.WriteHeader(http.StatusNoContent)
	})
}
