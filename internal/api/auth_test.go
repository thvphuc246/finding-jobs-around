package api

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/thvphuc246/finding-jobs-around/internal/password"
)

func TestSignupCreatesSession(t *testing.T) {
	db, _ := testDatabase(t)
	handler := Handler(db, localFeeds(), func() time.Time { return fixedNow })

	recorder := authRequest(t, handler, http.MethodPost, "/api/auth/signup", `{"username":"Alice_1","email":"Alice@Example.com","password":"password123"}`, nil)
	if recorder.Code != http.StatusCreated {
		t.Fatalf("status = %d, want 201; body %s", recorder.Code, recorder.Body.String())
	}
	if got := recorder.Header().Get("Cache-Control"); got != "private, no-store" {
		t.Errorf("Cache-Control = %q, want private, no-store", got)
	}
	var body userResponse
	if err := json.Unmarshal(recorder.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode body: %v", err)
	}
	if body.Username != "Alice_1" || body.Email != "Alice@Example.com" {
		t.Errorf("body = %+v", body)
	}

	cookie := sessionCookieFrom(t, recorder)
	if !cookie.HttpOnly {
		t.Error("session cookie is not HttpOnly")
	}
	if !cookie.Secure {
		t.Error("session cookie is not Secure")
	}
	if cookie.SameSite != http.SameSiteLaxMode {
		t.Errorf("session cookie SameSite = %v, want Lax", cookie.SameSite)
	}

	me := authRequest(t, handler, http.MethodGet, "/api/auth/me", "", cookie)
	if me.Code != http.StatusOK {
		t.Fatalf("me status = %d, want 200; body %s", me.Code, me.Body.String())
	}
	if got := me.Header().Get("Cache-Control"); got != "private, no-store" {
		t.Errorf("me Cache-Control = %q, want private, no-store", got)
	}
	if err := json.Unmarshal(me.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode me body: %v", err)
	}
	if body.Username != "Alice_1" || body.Email != "Alice@Example.com" {
		t.Errorf("me body = %+v", body)
	}
}

func TestSignupRejectsTakenUsernameAndEmail(t *testing.T) {
	db, _ := testDatabase(t)
	handler := Handler(db, localFeeds(), func() time.Time { return fixedNow })

	signup := authRequest(t, handler, http.MethodPost, "/api/auth/signup", `{"username":"alice","email":"alice@example.com","password":"password123"}`, nil)
	if signup.Code != http.StatusCreated {
		t.Fatalf("first signup status = %d, want 201; body %s", signup.Code, signup.Body.String())
	}

	tests := []struct {
		name string
		body string
		want string
	}{
		{name: "username in other case", body: `{"username":"ALICE","email":"other@example.com","password":"password123"}`, want: "username taken"},
		{name: "email in other case", body: `{"username":"other","email":"ALICE@example.com","password":"password123"}`, want: "email taken"},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			recorder := authRequest(t, handler, http.MethodPost, "/api/auth/signup", test.body, nil)
			if recorder.Code != http.StatusConflict {
				t.Fatalf("status = %d, want 409; body %s", recorder.Code, recorder.Body.String())
			}
			assertError(t, recorder, test.want)
		})
	}
}

func TestLoginByUsernameAndEmail(t *testing.T) {
	db, _ := testDatabase(t)
	handler := Handler(db, localFeeds(), func() time.Time { return fixedNow })

	signup := authRequest(t, handler, http.MethodPost, "/api/auth/signup", `{"username":"alice","email":"alice@example.com","password":"password123"}`, nil)
	if signup.Code != http.StatusCreated {
		t.Fatalf("signup status = %d, want 201; body %s", signup.Code, signup.Body.String())
	}

	for _, identifier := range []string{"alice", "ALICE@example.com"} {
		t.Run(identifier, func(t *testing.T) {
			recorder := authRequest(t, handler, http.MethodPost, "/api/auth/login", `{"login":"`+identifier+`","password":"password123"}`, nil)
			if recorder.Code != http.StatusOK {
				t.Fatalf("status = %d, want 200; body %s", recorder.Code, recorder.Body.String())
			}
			sessionCookieFrom(t, recorder)
		})
	}

	wrongPassword := authRequest(t, handler, http.MethodPost, "/api/auth/login", `{"login":"alice","password":"wrong password"}`, nil)
	unknownUser := authRequest(t, handler, http.MethodPost, "/api/auth/login", `{"login":"nobody","password":"password123"}`, nil)
	for name, recorder := range map[string]*httptest.ResponseRecorder{"wrong password": wrongPassword, "unknown user": unknownUser} {
		if recorder.Code != http.StatusUnauthorized {
			t.Fatalf("%s status = %d, want 401", name, recorder.Code)
		}
	}
	if wrongPassword.Body.String() != unknownUser.Body.String() {
		t.Errorf("wrong password body %q differs from unknown user body %q", wrongPassword.Body.String(), unknownUser.Body.String())
	}
	assertError(t, wrongPassword, loginError)
}

func TestLoginLocksAfterRepeatedFailures(t *testing.T) {
	db, _ := testDatabase(t)
	now := fixedNow
	handler := Handler(db, localFeeds(), func() time.Time { return now })

	signup := authRequest(t, handler, http.MethodPost, "/api/auth/signup", `{"username":"alice","email":"alice@example.com","password":"password123"}`, nil)
	if signup.Code != http.StatusCreated {
		t.Fatalf("signup status = %d, want 201; body %s", signup.Code, signup.Body.String())
	}

	for i := 0; i < maxLoginFailures; i++ {
		recorder := authRequest(t, handler, http.MethodPost, "/api/auth/login", `{"login":"alice","password":"wrong password"}`, nil)
		if recorder.Code != http.StatusUnauthorized {
			t.Fatalf("attempt %d status = %d, want 401; body %s", i+1, recorder.Code, recorder.Body.String())
		}
	}

	locked := authRequest(t, handler, http.MethodPost, "/api/auth/login", `{"login":"ALICE","password":"password123"}`, nil)
	if locked.Code != http.StatusTooManyRequests {
		t.Fatalf("locked status = %d, want 429; body %s", locked.Code, locked.Body.String())
	}
	if got := locked.Header().Get("Retry-After"); got != "900" {
		t.Errorf("Retry-After = %q, want 900", got)
	}
	assertError(t, locked, tooManyLogins)

	now = fixedNow.Add(16 * time.Minute)
	unlocked := authRequest(t, handler, http.MethodPost, "/api/auth/login", `{"login":"ALICE","password":"password123"}`, nil)
	if unlocked.Code != http.StatusOK {
		t.Fatalf("unlocked status = %d, want 200; body %s", unlocked.Code, unlocked.Body.String())
	}
}

func TestLoginLocksUnknownLogins(t *testing.T) {
	db, _ := testDatabase(t)
	handler := Handler(db, localFeeds(), func() time.Time { return fixedNow })

	for i := 0; i < maxLoginFailures; i++ {
		recorder := authRequest(t, handler, http.MethodPost, "/api/auth/login", `{"login":"nobody","password":"password123"}`, nil)
		if recorder.Code != http.StatusUnauthorized {
			t.Fatalf("attempt %d status = %d, want 401; body %s", i+1, recorder.Code, recorder.Body.String())
		}
	}

	locked := authRequest(t, handler, http.MethodPost, "/api/auth/login", `{"login":"nobody","password":"password123"}`, nil)
	if locked.Code != http.StatusTooManyRequests {
		t.Fatalf("locked status = %d, want 429; body %s", locked.Code, locked.Body.String())
	}
	if got := locked.Header().Get("Retry-After"); got != "900" {
		t.Errorf("Retry-After = %q, want 900", got)
	}
	assertError(t, locked, tooManyLogins)
}

func TestLoginSuccessClearsFailures(t *testing.T) {
	db, _ := testDatabase(t)
	handler := Handler(db, localFeeds(), func() time.Time { return fixedNow })

	signup := authRequest(t, handler, http.MethodPost, "/api/auth/signup", `{"username":"alice","email":"alice@example.com","password":"password123"}`, nil)
	if signup.Code != http.StatusCreated {
		t.Fatalf("signup status = %d, want 201; body %s", signup.Code, signup.Body.String())
	}

	for i := 0; i < maxLoginFailures-1; i++ {
		recorder := authRequest(t, handler, http.MethodPost, "/api/auth/login", `{"login":"alice","password":"wrong password"}`, nil)
		if recorder.Code != http.StatusUnauthorized {
			t.Fatalf("first round attempt %d status = %d, want 401; body %s", i+1, recorder.Code, recorder.Body.String())
		}
	}

	success := authRequest(t, handler, http.MethodPost, "/api/auth/login", `{"login":"alice","password":"password123"}`, nil)
	if success.Code != http.StatusOK {
		t.Fatalf("success status = %d, want 200; body %s", success.Code, success.Body.String())
	}

	for i := 0; i < maxLoginFailures-1; i++ {
		recorder := authRequest(t, handler, http.MethodPost, "/api/auth/login", `{"login":"alice","password":"wrong password"}`, nil)
		if recorder.Code != http.StatusUnauthorized {
			t.Fatalf("second round attempt %d status = %d, want 401; body %s", i+1, recorder.Code, recorder.Body.String())
		}
	}

	again := authRequest(t, handler, http.MethodPost, "/api/auth/login", `{"login":"alice","password":"password123"}`, nil)
	if again.Code != http.StatusOK {
		t.Fatalf("status after a successful login = %d, want 200; body %s", again.Code, again.Body.String())
	}
}

func TestLoginConcurrentFailuresShareLimit(t *testing.T) {
	db, _ := testDatabase(t)
	handler := Handler(db, localFeeds(), func() time.Time { return fixedNow })

	signup := authRequest(t, handler, http.MethodPost, "/api/auth/signup", `{"username":"alice","email":"alice@example.com","password":"password123"}`, nil)
	if signup.Code != http.StatusCreated {
		t.Fatalf("signup status = %d, want 201; body %s", signup.Code, signup.Body.String())
	}

	const attempts = 40
	statuses := make(chan int, attempts)
	var wg sync.WaitGroup
	for i := 0; i < attempts; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			recorder := authRequest(t, handler, http.MethodPost, "/api/auth/login", `{"login":"alice","password":"wrong password"}`, nil)
			statuses <- recorder.Code
		}()
	}
	wg.Wait()
	close(statuses)

	counts := map[int]int{}
	for status := range statuses {
		counts[status]++
	}
	if counts[http.StatusTooManyRequests] != attempts-maxLoginFailures {
		t.Errorf("429 responses = %d, want %d; all = %v", counts[http.StatusTooManyRequests], attempts-maxLoginFailures, counts)
	}
	if got := counts[http.StatusUnauthorized] + counts[http.StatusServiceUnavailable]; got != maxLoginFailures {
		t.Errorf("401 or 503 responses = %d, want %d; all = %v", got, maxLoginFailures, counts)
	}
}

func TestLoginLockSharedAcrossUsernameAndEmail(t *testing.T) {
	db, _ := testDatabase(t)
	handler := Handler(db, localFeeds(), func() time.Time { return fixedNow })

	signup := authRequest(t, handler, http.MethodPost, "/api/auth/signup", `{"username":"alice","email":"alice@example.com","password":"password123"}`, nil)
	if signup.Code != http.StatusCreated {
		t.Fatalf("signup status = %d, want 201; body %s", signup.Code, signup.Body.String())
	}

	for i := 0; i < 5; i++ {
		for _, login := range []string{"alice", "alice@example.com"} {
			recorder := authRequest(t, handler, http.MethodPost, "/api/auth/login", `{"login":"`+login+`","password":"wrong password"}`, nil)
			if recorder.Code != http.StatusUnauthorized {
				t.Fatalf("login %q attempt %d status = %d, want 401; body %s", login, i+1, recorder.Code, recorder.Body.String())
			}
		}
	}

	for _, login := range []string{"alice", "alice@example.com"} {
		locked := authRequest(t, handler, http.MethodPost, "/api/auth/login", `{"login":"`+login+`","password":"password123"}`, nil)
		if locked.Code != http.StatusTooManyRequests {
			t.Fatalf("login %q status = %d, want 429; body %s", login, locked.Code, locked.Body.String())
		}
		assertError(t, locked, tooManyLogins)
	}
}

func TestLoginFailureStoresHashedKey(t *testing.T) {
	db, conn := testDatabase(t)
	handler := Handler(db, localFeeds(), func() time.Time { return fixedNow })

	const login = "nobody@example.com"
	recorder := authRequest(t, handler, http.MethodPost, "/api/auth/login", `{"login":"`+login+`","password":"password123"}`, nil)
	if recorder.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, want 401; body %s", recorder.Code, recorder.Body.String())
	}

	var key string
	if err := conn.QueryRow(t.Context(), `SELECT login FROM login_failures`).Scan(&key); err != nil {
		t.Fatalf("read login failure: %v", err)
	}
	if len(key) != 64 {
		t.Errorf("stored key length = %d, want 64", len(key))
	}
	if strings.Contains(strings.ToLower(key), strings.ToLower(login)) || key == login {
		t.Errorf("stored key %q contains the login text", key)
	}
}

func TestLogoutInvalidatesSession(t *testing.T) {
	db, _ := testDatabase(t)
	handler := Handler(db, localFeeds(), func() time.Time { return fixedNow })

	signup := authRequest(t, handler, http.MethodPost, "/api/auth/signup", `{"username":"alice","email":"alice@example.com","password":"password123"}`, nil)
	cookie := sessionCookieFrom(t, signup)

	logout := authRequest(t, handler, http.MethodPost, "/api/auth/logout", `{}`, cookie)
	if logout.Code != http.StatusNoContent {
		t.Fatalf("logout status = %d, want 204; body %s", logout.Code, logout.Body.String())
	}
	cleared := sessionCookieFrom(t, logout)
	if cleared.MaxAge != -1 {
		t.Errorf("cleared cookie MaxAge = %d, want -1", cleared.MaxAge)
	}

	me := authRequest(t, handler, http.MethodGet, "/api/auth/me", "", cookie)
	if me.Code != http.StatusUnauthorized {
		t.Fatalf("me status after logout = %d, want 401", me.Code)
	}
}

func TestExpiredSessionIsRejected(t *testing.T) {
	db, _ := testDatabase(t)
	current := fixedNow
	handler := Handler(db, localFeeds(), func() time.Time { return current })

	signup := authRequest(t, handler, http.MethodPost, "/api/auth/signup", `{"username":"alice","email":"alice@example.com","password":"password123"}`, nil)
	cookie := sessionCookieFrom(t, signup)

	current = fixedNow.Add(31 * 24 * time.Hour)
	me := authRequest(t, handler, http.MethodGet, "/api/auth/me", "", cookie)
	if me.Code != http.StatusUnauthorized {
		t.Fatalf("me status = %d, want 401", me.Code)
	}
}

func TestLoginRejectsLongLoginWithoutDatabaseRow(t *testing.T) {
	db, conn := testDatabase(t)
	handler := Handler(db, localFeeds(), func() time.Time { return fixedNow })

	recorder := authRequest(t, handler, http.MethodPost, "/api/auth/login", `{"login":"`+strings.Repeat("a", 255)+`","password":"password123"}`, nil)
	if recorder.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, want 401; body %s", recorder.Code, recorder.Body.String())
	}
	assertError(t, recorder, loginError)

	var rows int
	if err := conn.QueryRow(t.Context(), `SELECT count(*) FROM login_failures`).Scan(&rows); err != nil {
		t.Fatalf("count login failures: %v", err)
	}
	if rows != 0 {
		t.Errorf("login_failures rows = %d, want 0", rows)
	}
}

func TestLoginStopsRecordingUnknownLoginsAtTableLimit(t *testing.T) {
	db, conn := testDatabase(t)
	handler := Handler(db, localFeeds(), func() time.Time { return fixedNow })

	signup := authRequest(t, handler, http.MethodPost, "/api/auth/signup", `{"username":"alice","email":"alice@example.com","password":"password123"}`, nil)
	if signup.Code != http.StatusCreated {
		t.Fatalf("signup status = %d, want 201; body %s", signup.Code, signup.Body.String())
	}

	if _, err := conn.Exec(t.Context(), `
INSERT INTO login_failures (login, failed_at)
SELECT 'filler-' || n, $1
FROM generate_series(1, 10000) AS n`, fixedNow); err != nil {
		t.Fatalf("fill login_failures: %v", err)
	}

	unknown := authRequest(t, handler, http.MethodPost, "/api/auth/login", `{"login":"nobody","password":"password123"}`, nil)
	if unknown.Code != http.StatusUnauthorized {
		t.Fatalf("unknown login status = %d, want 401; body %s", unknown.Code, unknown.Body.String())
	}
	var rows int
	if err := conn.QueryRow(t.Context(), `SELECT count(*) FROM login_failures`).Scan(&rows); err != nil {
		t.Fatalf("count login failures: %v", err)
	}
	if rows != 10000 {
		t.Errorf("rows after unknown login = %d, want 10000", rows)
	}

	existing := authRequest(t, handler, http.MethodPost, "/api/auth/login", `{"login":"alice","password":"wrong password"}`, nil)
	if existing.Code != http.StatusUnauthorized {
		t.Fatalf("existing user login status = %d, want 401; body %s", existing.Code, existing.Body.String())
	}
	if err := conn.QueryRow(t.Context(), `SELECT count(*) FROM login_failures`).Scan(&rows); err != nil {
		t.Fatalf("count login failures: %v", err)
	}
	if rows != 10001 {
		t.Errorf("rows after existing user failure = %d, want 10001", rows)
	}
}

func TestWritePasswordFailureMapsErrBusy(t *testing.T) {
	recorder := httptest.NewRecorder()
	writePasswordFailure(recorder, password.ErrBusy, "verify password", "failed to log in")
	if recorder.Code != http.StatusServiceUnavailable {
		t.Fatalf("status = %d, want 503", recorder.Code)
	}
	if got := recorder.Header().Get("Retry-After"); got != "5" {
		t.Errorf("Retry-After = %q, want 5", got)
	}
	assertError(t, recorder, busyError)
}

func TestDeleteAccount(t *testing.T) {
	db, conn := testDatabase(t)
	handler := Handler(db, localFeeds(), func() time.Time { return fixedNow })

	signup := authRequest(t, handler, http.MethodPost, "/api/auth/signup", `{"username":"alice","email":"alice@example.com","password":"password123"}`, nil)
	cookie := sessionCookieFrom(t, signup)

	wrong := authRequest(t, handler, http.MethodDelete, "/api/auth/me", `{"password":"wrong password"}`, cookie)
	if wrong.Code != http.StatusUnauthorized {
		t.Fatalf("wrong password status = %d, want 401", wrong.Code)
	}
	assertError(t, wrong, "password is wrong")

	deleted := authRequest(t, handler, http.MethodDelete, "/api/auth/me", `{"password":"password123"}`, cookie)
	if deleted.Code != http.StatusNoContent {
		t.Fatalf("delete status = %d, want 204; body %s", deleted.Code, deleted.Body.String())
	}

	var id int64
	var username, email string
	var passwordHash *string
	var deletedAt *time.Time
	if err := conn.QueryRow(t.Context(), `
SELECT id, username, email, password_hash, deleted_at
FROM users
WHERE lower(email) = 'alice@example.com'`).Scan(&id, &username, &email, &passwordHash, &deletedAt); err != nil {
		t.Fatalf("read user: %v", err)
	}
	if deletedAt == nil {
		t.Error("deleted_at is not set")
	}
	if passwordHash != nil {
		t.Errorf("password_hash = %q, want NULL", *passwordHash)
	}
	if username != "alice" || email != "alice@example.com" {
		t.Errorf("deleted user keeps %q and %q", username, email)
	}
	var sessions int
	if err := conn.QueryRow(t.Context(), `SELECT count(*) FROM sessions WHERE user_id = $1`, id).Scan(&sessions); err != nil {
		t.Fatalf("count sessions: %v", err)
	}
	if sessions != 0 {
		t.Errorf("sessions left = %d, want 0", sessions)
	}

	relogin := authRequest(t, handler, http.MethodPost, "/api/auth/login", `{"login":"alice","password":"password123"}`, nil)
	if relogin.Code != http.StatusUnauthorized {
		t.Fatalf("login after delete status = %d, want 401", relogin.Code)
	}

	again := authRequest(t, handler, http.MethodPost, "/api/auth/signup", `{"username":"alice","email":"alice@example.com","password":"password123"}`, nil)
	if again.Code != http.StatusCreated {
		t.Fatalf("second signup status = %d, want 201; body %s", again.Code, again.Body.String())
	}
	var newID int64
	if err := conn.QueryRow(t.Context(), `SELECT id FROM users WHERE deleted_at IS NULL AND lower(email) = 'alice@example.com'`).Scan(&newID); err != nil {
		t.Fatalf("read new user: %v", err)
	}
	if newID == id {
		t.Errorf("second signup reused id %d", id)
	}
}

func TestDeleteAccountLocksAfterRepeatedFailures(t *testing.T) {
	db, conn := testDatabase(t)
	handler := Handler(db, localFeeds(), func() time.Time { return fixedNow })

	signup := authRequest(t, handler, http.MethodPost, "/api/auth/signup", `{"username":"alice","email":"alice@example.com","password":"password123"}`, nil)
	cookie := sessionCookieFrom(t, signup)

	for i := 0; i < maxLoginFailures; i++ {
		wrong := authRequest(t, handler, http.MethodDelete, "/api/auth/me", `{"password":"wrong password"}`, cookie)
		if wrong.Code != http.StatusUnauthorized {
			t.Fatalf("attempt %d status = %d, want 401; body %s", i+1, wrong.Code, wrong.Body.String())
		}
	}

	locked := authRequest(t, handler, http.MethodDelete, "/api/auth/me", `{"password":"password123"}`, cookie)
	if locked.Code != http.StatusTooManyRequests {
		t.Fatalf("locked status = %d, want 429; body %s", locked.Code, locked.Body.String())
	}
	if got := locked.Header().Get("Retry-After"); got != "900" {
		t.Errorf("Retry-After = %q, want 900", got)
	}
	assertError(t, locked, tooManyLogins)

	var users int
	if err := conn.QueryRow(t.Context(), `SELECT count(*) FROM users WHERE deleted_at IS NULL AND lower(email) = 'alice@example.com'`).Scan(&users); err != nil {
		t.Fatalf("count users: %v", err)
	}
	if users != 1 {
		t.Errorf("active users = %d, want 1", users)
	}
}

func TestLoginAndAccountDeletionShareLimit(t *testing.T) {
	db, conn := testDatabase(t)
	handler := Handler(db, localFeeds(), func() time.Time { return fixedNow })

	signup := authRequest(t, handler, http.MethodPost, "/api/auth/signup", `{"username":"alice","email":"alice@example.com","password":"password123"}`, nil)
	cookie := sessionCookieFrom(t, signup)

	for i := 0; i < 5; i++ {
		login := authRequest(t, handler, http.MethodPost, "/api/auth/login", `{"login":"alice","password":"wrong password"}`, nil)
		if login.Code != http.StatusUnauthorized {
			t.Fatalf("login attempt %d status = %d, want 401", i+1, login.Code)
		}
		del := authRequest(t, handler, http.MethodDelete, "/api/auth/me", `{"password":"wrong password"}`, cookie)
		if del.Code != http.StatusUnauthorized {
			t.Fatalf("delete attempt %d status = %d, want 401", i+1, del.Code)
		}
	}

	locked := authRequest(t, handler, http.MethodDelete, "/api/auth/me", `{"password":"password123"}`, cookie)
	if locked.Code != http.StatusTooManyRequests {
		t.Fatalf("status = %d, want 429; body %s", locked.Code, locked.Body.String())
	}
	var users int
	if err := conn.QueryRow(t.Context(), `SELECT count(*) FROM users WHERE deleted_at IS NULL AND lower(email) = 'alice@example.com'`).Scan(&users); err != nil {
		t.Fatalf("count users: %v", err)
	}
	if users != 1 {
		t.Errorf("active users = %d, want 1", users)
	}
}

func TestAuthRejectsWrongContentType(t *testing.T) {
	db, _ := testDatabase(t)
	handler := Handler(db, localFeeds(), func() time.Time { return fixedNow })

	request := httptest.NewRequest(http.MethodPost, "/api/auth/signup", strings.NewReader(`{"username":"alice","email":"alice@example.com","password":"password123"}`))
	request.Header.Set("Content-Type", "text/plain")
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusUnsupportedMediaType {
		t.Fatalf("status = %d, want 415; body %s", recorder.Code, recorder.Body.String())
	}
}

func TestValidateSignup(t *testing.T) {
	username := "alice"
	email := "alice@example.com"
	passwordText := "password"

	tests := []struct {
		name     string
		username string
		email    string
		password string
		want     bool
	}{
		{name: "valid", username: username, email: email, password: passwordText, want: true},
		{name: "username 2", username: "ab", email: email, password: passwordText},
		{name: "username 3", username: "abc", email: email, password: passwordText, want: true},
		{name: "username 30", username: strings.Repeat("a", 30), email: email, password: passwordText, want: true},
		{name: "username 31", username: strings.Repeat("a", 31), email: email, password: passwordText},
		{name: "username with space", username: "al ice", email: email, password: passwordText},
		{name: "username with symbol", username: "alice!", email: email, password: passwordText},
		{name: "email with display name", username: username, email: "Alice <alice@example.com>", password: passwordText},
		{name: "email without at", username: username, email: "alice.example.com", password: passwordText},
		{name: "email too long", username: username, email: strings.Repeat("a", 250) + "@b.fi", password: passwordText},
		{name: "password 7", username: username, email: email, password: strings.Repeat("ä", 7)},
		{name: "password 8", username: username, email: email, password: strings.Repeat("ä", 8), want: true},
		{name: "password 128", username: username, email: email, password: strings.Repeat("ä", 128), want: true},
		{name: "password 129", username: username, email: email, password: strings.Repeat("ä", 129)},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got := validateSignup(test.username, test.email, test.password) == ""
			if got != test.want {
				t.Errorf("validateSignup(%q, %q, %d runes) valid = %v, want %v", test.username, test.email, len([]rune(test.password)), got, test.want)
			}
		})
	}
}

func authRequest(t *testing.T, handler http.Handler, method, target, body string, cookie *http.Cookie) *httptest.ResponseRecorder {
	t.Helper()
	var reader io.Reader
	if body != "" {
		reader = strings.NewReader(body)
	}
	request := httptest.NewRequest(method, target, reader)
	if body != "" {
		request.Header.Set("Content-Type", "application/json")
	}
	if cookie != nil {
		request.AddCookie(cookie)
	}
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)
	return recorder
}

func sessionCookieFrom(t *testing.T, recorder *httptest.ResponseRecorder) *http.Cookie {
	t.Helper()
	for _, cookie := range recorder.Result().Cookies() {
		if cookie.Name == sessionCookie {
			return cookie
		}
	}
	t.Fatalf("no %q cookie in %v", sessionCookie, recorder.Header())
	return nil
}
