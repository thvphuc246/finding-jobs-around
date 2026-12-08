package api

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
)

func TestFavouritesRequireLogin(t *testing.T) {
	db, _ := testDatabase(t)
	handler := Handler(db, localFeeds(), func() time.Time { return fixedNow })

	tests := []struct {
		name   string
		method string
		target string
		body   string
	}{
		{name: "list", method: http.MethodGet, target: "/api/favourites"},
		{name: "add", method: http.MethodPut, target: "/api/favourites/1", body: `{}`},
		{name: "remove", method: http.MethodDelete, target: "/api/favourites/1", body: `{}`},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			recorder := authRequest(t, handler, test.method, test.target, test.body, nil)
			if recorder.Code != http.StatusUnauthorized {
				t.Fatalf("status = %d, want 401; body %s", recorder.Code, recorder.Body.String())
			}
		})
	}
}

func TestFavouriteCompanies(t *testing.T) {
	db, conn := testDatabase(t)
	seed(t, db, conn, fixedNow)
	handler := Handler(db, localFeeds(), func() time.Time { return fixedNow })
	cookie := signupUser(t, handler, "alice", "alice@example.com")

	add := authRequest(t, handler, http.MethodPut, "/api/favourites/1", `{}`, cookie)
	if add.Code != http.StatusNoContent {
		t.Fatalf("add status = %d, want 204; body %s", add.Code, add.Body.String())
	}
	again := authRequest(t, handler, http.MethodPut, "/api/favourites/1", `{}`, cookie)
	if again.Code != http.StatusNoContent {
		t.Fatalf("second add status = %d, want 204; body %s", again.Code, again.Body.String())
	}
	if got := countRows(t, conn, "SELECT count(*) FROM favourites"); got != 1 {
		t.Fatalf("favourites rows = %d, want 1", got)
	}

	list := authRequest(t, handler, http.MethodGet, "/api/favourites", "", cookie)
	if list.Code != http.StatusOK {
		t.Fatalf("list status = %d, want 200; body %s", list.Code, list.Body.String())
	}
	if got := list.Header().Get("Cache-Control"); got != "private, no-store" {
		t.Errorf("Cache-Control = %q, want private, no-store", got)
	}
	companies := decodeFavourites(t, list)
	if len(companies) != 1 {
		t.Fatalf("companies = %d, want 1", len(companies))
	}
	company := companies[0]
	if company.CompanyID != 1 || company.CompanyName != "Alpha Oy" || company.Source != "members" {
		t.Errorf("company = %+v", company)
	}
	if company.Inactive {
		t.Error("company is marked inactive")
	}
	if company.Status != StatusHiring {
		t.Errorf("status = %q, want %q", company.Status, StatusHiring)
	}
	if company.CareersURL == nil || *company.CareersURL != "https://alpha.example/careers" {
		t.Errorf("careers URL = %v", company.CareersURL)
	}
	if company.CareersIsWebsite {
		t.Error("careers page is marked as the website")
	}
	wantTitles := []string{"New job", "Boundary job", "Old job", "Open application"}
	if len(company.Jobs) != len(wantTitles) {
		t.Fatalf("jobs = %d, want %d", len(company.Jobs), len(wantTitles))
	}
	for i, want := range wantTitles {
		if company.Jobs[i].Title != want {
			t.Errorf("job %d = %q, want %q", i, company.Jobs[i].Title, want)
		}
		if company.Jobs[i].OtherPlaces == nil {
			t.Errorf("job %d otherPlaces is null, want an empty list", i)
		}
	}
	if !company.Jobs[0].IsNew {
		t.Error("job seen two days ago is not new")
	}
	if company.Jobs[2].IsNew {
		t.Error("job seen ten days ago is new")
	}

	remove := authRequest(t, handler, http.MethodDelete, "/api/favourites/1", `{}`, cookie)
	if remove.Code != http.StatusNoContent {
		t.Fatalf("remove status = %d, want 204; body %s", remove.Code, remove.Body.String())
	}
	secondRemove := authRequest(t, handler, http.MethodDelete, "/api/favourites/1", `{}`, cookie)
	if secondRemove.Code != http.StatusNoContent {
		t.Fatalf("second remove status = %d, want 204; body %s", secondRemove.Code, secondRemove.Body.String())
	}

	list = authRequest(t, handler, http.MethodGet, "/api/favourites", "", cookie)
	if got := decodeFavourites(t, list); len(got) != 0 {
		t.Errorf("companies after remove = %d, want 0", len(got))
	}
}

func TestFavouriteUnknownCompany(t *testing.T) {
	db, conn := testDatabase(t)
	seed(t, db, conn, fixedNow)
	handler := Handler(db, localFeeds(), func() time.Time { return fixedNow })
	cookie := signupUser(t, handler, "alice", "alice@example.com")

	recorder := authRequest(t, handler, http.MethodPut, "/api/favourites/999999", `{}`, cookie)
	if recorder.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want 404; body %s", recorder.Code, recorder.Body.String())
	}
	assertError(t, recorder, "company not found")

	nonNumeric := authRequest(t, handler, http.MethodPut, "/api/favourites/abc", `{}`, cookie)
	if nonNumeric.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want 404; body %s", nonNumeric.Code, nonNumeric.Body.String())
	}
}

func TestFavouriteInactiveCompany(t *testing.T) {
	db, conn := testDatabase(t)
	seed(t, db, conn, fixedNow)
	handler := Handler(db, localFeeds(), func() time.Time { return fixedNow })
	cookie := signupUser(t, handler, "alice", "alice@example.com")

	add := authRequest(t, handler, http.MethodPut, "/api/favourites/1", `{}`, cookie)
	if add.Code != http.StatusNoContent {
		t.Fatalf("add status = %d, want 204; body %s", add.Code, add.Body.String())
	}
	if _, err := conn.Exec(context.Background(), "UPDATE companies SET inactive_at = $2 WHERE id = $1", 1, fixedNow); err != nil {
		t.Fatalf("deactivate company: %v", err)
	}

	list := authRequest(t, handler, http.MethodGet, "/api/favourites", "", cookie)
	companies := decodeFavourites(t, list)
	if len(companies) != 1 {
		t.Fatalf("companies = %d, want 1", len(companies))
	}
	company := companies[0]
	if !company.Inactive {
		t.Error("company is not marked inactive")
	}
	if company.Status != StatusUnknown {
		t.Errorf("status = %q, want %q", company.Status, StatusUnknown)
	}
	if len(company.Jobs) != 0 {
		t.Errorf("jobs = %d, want none", len(company.Jobs))
	}
}

func TestFavouritesArePerUser(t *testing.T) {
	db, conn := testDatabase(t)
	seed(t, db, conn, fixedNow)
	handler := Handler(db, localFeeds(), func() time.Time { return fixedNow })
	alice := signupUser(t, handler, "alice", "alice@example.com")
	bob := signupUser(t, handler, "bob", "bob@example.com")

	add := authRequest(t, handler, http.MethodPut, "/api/favourites/1", `{}`, alice)
	if add.Code != http.StatusNoContent {
		t.Fatalf("add status = %d, want 204; body %s", add.Code, add.Body.String())
	}

	list := authRequest(t, handler, http.MethodGet, "/api/favourites", "", bob)
	if got := decodeFavourites(t, list); len(got) != 0 {
		t.Errorf("bob sees %d favourites, want none", len(got))
	}
}

func TestDeletingAccountRemovesFavourites(t *testing.T) {
	db, conn := testDatabase(t)
	seed(t, db, conn, fixedNow)
	handler := Handler(db, localFeeds(), func() time.Time { return fixedNow })
	cookie := signupUser(t, handler, "alice", "alice@example.com")

	add := authRequest(t, handler, http.MethodPut, "/api/favourites/1", `{}`, cookie)
	if add.Code != http.StatusNoContent {
		t.Fatalf("add status = %d, want 204; body %s", add.Code, add.Body.String())
	}

	deleted := authRequest(t, handler, http.MethodDelete, "/api/auth/me", `{"password":"password123"}`, cookie)
	if deleted.Code != http.StatusNoContent {
		t.Fatalf("delete account status = %d, want 204; body %s", deleted.Code, deleted.Body.String())
	}

	if got := countRows(t, conn, "SELECT count(*) FROM favourites"); got != 0 {
		t.Errorf("favourites left = %d, want 0", got)
	}
}

func signupUser(t *testing.T, handler http.Handler, username, email string) *http.Cookie {
	t.Helper()
	recorder := authRequest(t, handler, http.MethodPost, "/api/auth/signup", `{"username":"`+username+`","email":"`+email+`","password":"password123"}`, nil)
	if recorder.Code != http.StatusCreated {
		t.Fatalf("signup %q status = %d, want 201; body %s", username, recorder.Code, recorder.Body.String())
	}
	return sessionCookieFrom(t, recorder)
}

func decodeFavourites(t *testing.T, recorder *httptest.ResponseRecorder) []FavouriteCompany {
	t.Helper()
	if recorder.Code != http.StatusOK {
		t.Fatalf("list status = %d, want 200; body %s", recorder.Code, recorder.Body.String())
	}
	var response FavouritesResponse
	if err := json.Unmarshal(recorder.Body.Bytes(), &response); err != nil {
		t.Fatalf("decode favourites: %v", err)
	}
	return response.Companies
}

func countRows(t *testing.T, conn *pgx.Conn, query string) int {
	t.Helper()
	var value int
	if err := conn.QueryRow(context.Background(), query).Scan(&value); err != nil {
		t.Fatalf("query %q: %v", query, err)
	}
	return value
}
