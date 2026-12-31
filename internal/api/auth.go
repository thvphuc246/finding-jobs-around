package api

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"log/slog"
	"mime"
	"net/http"
	"net/mail"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/thvphuc246/finding-jobs-around/internal/password"
	"github.com/thvphuc246/finding-jobs-around/internal/store"
)

const (
	sessionCookie = "session"
	sessionTTL    = 30 * 24 * time.Hour
	maxBodyBytes  = 4096

	maxLoginFailures    = 10
	loginFailureWindow  = 15 * time.Minute
	maxLoginBytes       = 254
	maxRecordedAttempts = 10000

	loginError    = "Email/username or password is wrong"
	tooManyLogins = "Too many failed attempts. Try again in 15 minutes."
	busyError     = "Too many requests right now. Try again in a moment."
)

var usernamePattern = regexp.MustCompile(`^[A-Za-z0-9_-]{3,30}$`)

type signupBody struct {
	Username string `json:"username"`
	Email    string `json:"email"`
	Password string `json:"password"`
}

type loginBody struct {
	Login    string `json:"login"`
	Password string `json:"password"`
}

type passwordBody struct {
	Password string `json:"password"`
}

type userResponse struct {
	Username string `json:"username"`
	Email    string `json:"email"`
}

func noStore(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "private, no-store")
		next(w, r)
	}
}

func signup(db *store.Store, now func() time.Time) http.HandlerFunc {
	return noStore(func(w http.ResponseWriter, r *http.Request) {
		var body signupBody
		if !decodeJSON(w, r, &body) {
			return
		}

		username := strings.TrimSpace(body.Username)
		email := strings.TrimSpace(body.Email)
		if message := validateSignup(username, email, body.Password); message != "" {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": message})
			return
		}

		hash, err := password.Hash(r.Context(), body.Password)
		if err != nil {
			writePasswordFailure(w, err, "hash password", "failed to create account")
			return
		}

		at := now()
		user, err := db.CreateUser(r.Context(), username, email, hash, at)
		switch {
		case errors.Is(err, store.ErrUsernameTaken):
			writeJSON(w, http.StatusConflict, map[string]string{"error": "username taken"})
			return
		case errors.Is(err, store.ErrEmailTaken):
			writeJSON(w, http.StatusConflict, map[string]string{"error": "email taken"})
			return
		case err != nil:
			slog.Error("create user", "error", err)
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "failed to create account"})
			return
		}

		if err := startSession(w, r, db, user.ID, at); err != nil {
			slog.Error("start session", "user_id", user.ID, "error", err)
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "failed to create account"})
			return
		}

		writeJSON(w, http.StatusCreated, userResponse{Username: user.Username, Email: user.Email})
	})
}

func login(db *store.Store, now func() time.Time) http.HandlerFunc {
	return noStore(func(w http.ResponseWriter, r *http.Request) {
		var body loginBody
		if !decodeJSON(w, r, &body) {
			return
		}

		identifier := strings.TrimSpace(body.Login)
		if len(identifier) > maxLoginBytes {
			writeJSON(w, http.StatusUnauthorized, map[string]string{"error": loginError})
			return
		}
		at := now()
		since := at.Add(-loginFailureWindow)
		user, hash, err := db.UserByLogin(r.Context(), identifier)
		if errors.Is(err, store.ErrUserNotFound) {
			recorded, err := db.RecordedLoginAttempts(r.Context(), maxRecordedAttempts)
			if err != nil {
				slog.Error("count recorded login attempts", "error", err)
				writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "failed to log in"})
				return
			}
			if recorded < maxRecordedAttempts {
				if !reserveLoginAttempt(w, r, db, loginKey(identifier), at, since, "failed to log in") {
					return
				}
			}
			if err := password.MatchNothing(r.Context(), body.Password); err != nil {
				writePasswordFailure(w, err, "verify password", "failed to log in")
				return
			}
			writeJSON(w, http.StatusUnauthorized, map[string]string{"error": loginError})
			return
		}
		if err != nil {
			slog.Error("find user by login", "error", err)
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "failed to log in"})
			return
		}

		key := userKey(user.ID)
		if !reserveLoginAttempt(w, r, db, key, at, since, "failed to log in") {
			return
		}

		ok, err := password.Verify(r.Context(), hash, body.Password)
		if err != nil {
			writePasswordFailure(w, err, "verify password", "failed to log in", "user_id", user.ID)
			return
		}
		if !ok {
			writeJSON(w, http.StatusUnauthorized, map[string]string{"error": loginError})
			return
		}

		if err := db.ClearLoginFailures(r.Context(), key); err != nil {
			slog.Error("clear login failures", "error", err)
		}

		if err := startSession(w, r, db, user.ID, at); err != nil {
			slog.Error("start session", "user_id", user.ID, "error", err)
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "failed to log in"})
			return
		}

		writeJSON(w, http.StatusOK, userResponse{Username: user.Username, Email: user.Email})
	})
}

func writePasswordFailure(w http.ResponseWriter, err error, logMessage, responseMessage string, attrs ...any) {
	if errors.Is(err, password.ErrBusy) {
		w.Header().Set("Retry-After", "5")
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": busyError})
		return
	}
	slog.Error(logMessage, append(attrs, "error", err)...)
	writeJSON(w, http.StatusInternalServerError, map[string]string{"error": responseMessage})
}

func reserveLoginAttempt(w http.ResponseWriter, r *http.Request, db *store.Store, key string, at, since time.Time, errorMessage string) bool {
	allowed, err := db.ReserveLoginAttempt(r.Context(), key, at, since, maxLoginFailures)
	if err != nil {
		slog.Error("reserve login attempt", "error", err)
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": errorMessage})
		return false
	}
	if !allowed {
		w.Header().Set("Retry-After", "900")
		writeJSON(w, http.StatusTooManyRequests, map[string]string{"error": tooManyLogins})
		return false
	}
	return true
}

func userKey(userID int64) string {
	return hexKey("user:" + strconv.FormatInt(userID, 10))
}

func loginKey(login string) string {
	return hexKey("login:" + strings.ToLower(login))
}

func hexKey(value string) string {
	sum := sha256.Sum256([]byte(value))
	return hex.EncodeToString(sum[:])
}

func logout(db *store.Store) http.HandlerFunc {
	return noStore(func(w http.ResponseWriter, r *http.Request) {
		if !decodeJSON(w, r, &struct{}{}) {
			return
		}

		if cookie, err := r.Cookie(sessionCookie); err == nil {
			if token, err := base64.RawURLEncoding.DecodeString(cookie.Value); err == nil {
				sum := sha256.Sum256(token)
				if err := db.DeleteSession(r.Context(), sum[:]); err != nil {
					slog.Error("delete session", "error", err)
				}
			}
		}

		clearCookie(w)
		w.WriteHeader(http.StatusNoContent)
	})
}

func me(db *store.Store, now func() time.Time) http.HandlerFunc {
	return noStore(func(w http.ResponseWriter, r *http.Request) {
		user, _, ok := currentUser(r, db, now)
		if !ok {
			writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "not logged in"})
			return
		}
		writeJSON(w, http.StatusOK, userResponse{Username: user.Username, Email: user.Email})
	})
}

func deleteAccount(db *store.Store, now func() time.Time) http.HandlerFunc {
	return noStore(func(w http.ResponseWriter, r *http.Request) {
		user, _, ok := currentUser(r, db, now)
		if !ok {
			writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "not logged in"})
			return
		}

		var body passwordBody
		if !decodeJSON(w, r, &body) {
			return
		}

		hash, err := db.PasswordHash(r.Context(), user.ID)
		if err != nil {
			slog.Error("read password hash", "user_id", user.ID, "error", err)
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "failed to delete account"})
			return
		}
		at := now()
		if !reserveLoginAttempt(w, r, db, userKey(user.ID), at, at.Add(-loginFailureWindow), "failed to delete account") {
			return
		}
		matches, err := password.Verify(r.Context(), hash, body.Password)
		if err != nil {
			writePasswordFailure(w, err, "verify password", "failed to delete account", "user_id", user.ID)
			return
		}
		if !matches {
			writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "password is wrong"})
			return
		}

		if err := db.DeleteUser(r.Context(), user.ID, now()); err != nil {
			slog.Error("delete user", "user_id", user.ID, "error", err)
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "failed to delete account"})
			return
		}

		clearCookie(w)
		w.WriteHeader(http.StatusNoContent)
	})
}

func decodeJSON(w http.ResponseWriter, r *http.Request, dst any) bool {
	mediaType, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || mediaType != "application/json" {
		writeJSON(w, http.StatusUnsupportedMediaType, map[string]string{"error": "expected application/json"})
		return false
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxBodyBytes)
	if err := json.NewDecoder(r.Body).Decode(dst); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid request"})
		return false
	}
	return true
}

func validateSignup(username, email, passwordText string) string {
	if !usernamePattern.MatchString(username) {
		return "Username must be 3 to 30 letters, numbers, underscores or hyphens."
	}
	if len(email) > 254 {
		return "Enter a valid email address."
	}
	address, err := mail.ParseAddress(email)
	if err != nil || address.Address != email {
		return "Enter a valid email address."
	}
	length := utf8.RuneCountInString(passwordText)
	if length < 8 || length > 128 {
		return "Password must be 8 to 128 characters."
	}
	return ""
}

func startSession(w http.ResponseWriter, r *http.Request, db *store.Store, userID int64, now time.Time) error {
	token := make([]byte, 32)
	if _, err := rand.Read(token); err != nil {
		return err
	}
	sum := sha256.Sum256(token)
	if err := db.CreateSession(r.Context(), sum[:], userID, now, now.Add(sessionTTL)); err != nil {
		return err
	}
	http.SetCookie(w, &http.Cookie{
		Name:     sessionCookie,
		Value:    base64.RawURLEncoding.EncodeToString(token),
		Path:     "/",
		HttpOnly: true,
		Secure:   true,
		SameSite: http.SameSiteLaxMode,
		MaxAge:   int(sessionTTL.Seconds()),
	})
	return nil
}

func currentUser(r *http.Request, db *store.Store, now func() time.Time) (store.User, []byte, bool) {
	cookie, err := r.Cookie(sessionCookie)
	if err != nil {
		return store.User{}, nil, false
	}
	token, err := base64.RawURLEncoding.DecodeString(cookie.Value)
	if err != nil {
		return store.User{}, nil, false
	}
	sum := sha256.Sum256(token)
	user, err := db.SessionUser(r.Context(), sum[:], now())
	if errors.Is(err, store.ErrNoSession) {
		return store.User{}, nil, false
	}
	if err != nil {
		slog.Error("read session user", "error", err)
		return store.User{}, nil, false
	}
	return user, sum[:], true
}

func clearCookie(w http.ResponseWriter) {
	http.SetCookie(w, &http.Cookie{
		Name:     sessionCookie,
		Value:    "",
		Path:     "/",
		HttpOnly: true,
		Secure:   true,
		SameSite: http.SameSiteLaxMode,
		MaxAge:   -1,
	})
}
