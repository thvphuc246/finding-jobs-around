package api

import (
	"errors"
	"log/slog"
	"net/http"
	"strconv"
	"time"

	"github.com/thvphuc246/finding-jobs-around/internal/store"
)

type FavouriteCompany struct {
	CompanyID        int64   `json:"companyId"`
	CompanyName      string  `json:"companyName"`
	Source           string  `json:"source"`
	Inactive         bool    `json:"inactive"`
	CareersURL       *string `json:"careersUrl"`
	CareersIsWebsite bool    `json:"careersIsWebsite"`
	Status           string  `json:"status"`
	Jobs             []Job   `json:"jobs"`
}

type FavouritesResponse struct {
	Companies []FavouriteCompany `json:"companies"`
}

func listFavourites(db *store.Store, now func() time.Time) http.HandlerFunc {
	return noStore(func(w http.ResponseWriter, r *http.Request) {
		user, _, ok := currentUser(r, db, now)
		if !ok {
			writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "not logged in"})
			return
		}

		companies, jobs, err := db.Favourites(r.Context(), user.ID)
		if err != nil {
			slog.Error("list favourites", "user_id", user.ID, "error", err)
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "failed to load favourites"})
			return
		}

		writeJSON(w, http.StatusOK, FavouritesResponse{Companies: buildFavourites(companies, jobs, now())})
	})
}

func addFavourite(db *store.Store, now func() time.Time) http.HandlerFunc {
	return noStore(func(w http.ResponseWriter, r *http.Request) {
		user, _, ok := currentUser(r, db, now)
		if !ok {
			writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "not logged in"})
			return
		}
		if !decodeJSON(w, r, &struct{}{}) {
			return
		}

		companyID, ok := favouriteCompanyID(r)
		if !ok {
			writeJSON(w, http.StatusNotFound, map[string]string{"error": "company not found"})
			return
		}

		if err := db.AddFavourite(r.Context(), user.ID, companyID, now()); err != nil {
			if errors.Is(err, store.ErrCompanyNotFound) {
				writeJSON(w, http.StatusNotFound, map[string]string{"error": "company not found"})
				return
			}
			slog.Error("add favourite", "user_id", user.ID, "company_id", companyID, "error", err)
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "failed to save favourite"})
			return
		}

		w.WriteHeader(http.StatusNoContent)
	})
}

func removeFavourite(db *store.Store, now func() time.Time) http.HandlerFunc {
	return noStore(func(w http.ResponseWriter, r *http.Request) {
		user, _, ok := currentUser(r, db, now)
		if !ok {
			writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "not logged in"})
			return
		}
		if !decodeJSON(w, r, &struct{}{}) {
			return
		}

		companyID, ok := favouriteCompanyID(r)
		if !ok {
			writeJSON(w, http.StatusNotFound, map[string]string{"error": "company not found"})
			return
		}

		if err := db.RemoveFavourite(r.Context(), user.ID, companyID); err != nil {
			slog.Error("remove favourite", "user_id", user.ID, "company_id", companyID, "error", err)
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "failed to remove favourite"})
			return
		}

		w.WriteHeader(http.StatusNoContent)
	})
}

func favouriteCompanyID(r *http.Request) (int64, bool) {
	id, err := strconv.ParseInt(r.PathValue("companyId"), 10, 64)
	if err != nil {
		return 0, false
	}
	return id, true
}

func buildFavourites(companies []store.FavouriteCompany, jobs []store.MapJob, now time.Time) []FavouriteCompany {
	byCompany := make(map[int64][]store.MapJob, len(companies))
	for _, job := range jobs {
		byCompany[job.CompanyID] = append(byCompany[job.CompanyID], job)
	}

	result := make([]FavouriteCompany, 0, len(companies))
	for _, company := range companies {
		favourite := FavouriteCompany{
			CompanyID:        company.ID,
			CompanyName:      company.Name,
			Source:           company.Source,
			Inactive:         company.Inactive,
			CareersURL:       company.CareersURL,
			CareersIsWebsite: company.CareersIsWebsite,
			Status:           StatusUnknown,
			Jobs:             []Job{},
		}
		if company.Inactive {
			result = append(result, favourite)
			continue
		}

		for _, job := range byCompany[company.ID] {
			favourite.Jobs = append(favourite.Jobs, Job{
				ID:              job.ID,
				Title:           job.Title,
				URL:             job.URL,
				IsNew:           job.FirstSeenAt.After(now.Add(-newWindow)),
				OpenApplication: job.OpenApplication,
				Remote:          job.Remote,
				OtherPlaces:     []Place{},
				Requirements:    apiRequirements(job.Requirements),
			})
		}
		careersReadable := company.CareersURL != nil && !company.CareersUnreachable && !company.CareersIsWebsite
		favourite.Status = Status(careersReadable, company.HasFeed, favourite.Jobs)
		result = append(result, favourite)
	}
	return result
}
