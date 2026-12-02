package identity

import (
	"errors"
	"net"
	"net/http"
	"regexp"
	"strings"
	"sync"
	"time"
	"unicode/utf8"
)

var (
	ErrNotFound           = errors.New("not found")
	ErrConflict           = errors.New("conflict")
	ErrInvalidCredentials = errors.New("invalid credentials")
	ErrBootstrapClosed    = errors.New("bootstrap closed")
	ErrBootstrapRejected  = errors.New("bootstrap rejected")
	ErrBootstrapDisabled  = errors.New("bootstrap disabled")
	ErrLastAdmin          = errors.New("last admin")
	ErrLastOwner          = errors.New("last owner")
	ErrSelf               = errors.New("self")
	ErrForbidden          = errors.New("forbidden")
	ErrRateLimited        = errors.New("rate limited")
	ErrInvalid            = errors.New("invalid")
)

var (
	usernamePattern = regexp.MustCompile(`^[a-z][a-z0-9-]{2,31}$`)
	emailPattern    = regexp.MustCompile(`^[^@\s]+@[^@\s]+\.[^@\s]+$`)
)

const (
	// SessionCookie is the HttpOnly session cookie. CSRFCookie is readable by the page.
	SessionCookie = "aflow_session"
	CSRFCookie    = "aflow_csrf"
)

// FieldFailure is one validation error.
type FieldFailure struct {
	Field   string
	Code    string
	Message string
}

// Invalid is a set of field failures.
type Invalid struct {
	Fields []FieldFailure
}

func (e *Invalid) Error() string { return "invalid" }

// Limiter is a per-process login limiter. It is not shared across servers.
type Limiter struct {
	mu     sync.Mutex
	hits   map[string][]time.Time
	limit  int
	window time.Duration
}

func NewLimiter(limit int, window time.Duration) *Limiter {
	return &Limiter{hits: map[string][]time.Time{}, limit: limit, window: window}
}

// Allow records an attempt and reports whether it is still under the limit.
func (l *Limiter) Allow(key string, now time.Time) bool {
	if l == nil {
		return true
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	cutoff := now.Add(-l.window)
	kept := l.hits[key][:0]
	for _, at := range l.hits[key] {
		if at.After(cutoff) {
			kept = append(kept, at)
		}
	}
	if len(kept) >= l.limit {
		l.hits[key] = kept
		return false
	}
	l.hits[key] = append(kept, now)
	return true
}

func validateIdentity(username, email, displayName, password string) []FieldFailure {
	var fields []FieldFailure
	username = strings.ToLower(strings.TrimSpace(username))
	email = strings.ToLower(strings.TrimSpace(email))
	displayName = strings.TrimSpace(displayName)
	if !usernamePattern.MatchString(username) {
		fields = append(fields, FieldFailure{Field: "username", Code: "invalid", Message: "Use 3–32 characters: start with a letter, then letters, digits, or hyphens."})
	}
	if !emailPattern.MatchString(email) || len(email) > 254 {
		fields = append(fields, FieldFailure{Field: "email", Code: "invalid", Message: "Enter an email address."})
	}
	if displayName == "" || utf8.RuneCountInString(displayName) > 80 {
		fields = append(fields, FieldFailure{Field: "display_name", Code: "invalid", Message: "Enter a display name up to 80 characters."})
	}
	if !validPassword(password, username) {
		fields = append(fields, FieldFailure{Field: "password", Code: "invalid", Message: "Use 12–128 characters, and do not repeat the username."})
	}
	return fields
}

func validPassword(password, username string) bool {
	if len(password) < 12 || len(password) > 128 {
		return false
	}
	return !strings.EqualFold(password, username)
}

func normalize(value string) string {
	return strings.ToLower(strings.TrimSpace(value))
}

func slugify(name string) string {
	name = strings.ToLower(strings.TrimSpace(name))
	var b strings.Builder
	dash := false
	for _, r := range name {
		switch {
		case r >= 'a' && r <= 'z' || r >= '0' && r <= '9':
			b.WriteRune(r)
			dash = false
		default:
			if !dash && b.Len() > 0 {
				b.WriteByte('-')
				dash = true
			}
		}
	}
	return strings.Trim(b.String(), "-")
}

func clientIP(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}
