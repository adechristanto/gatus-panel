package panel

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"os"
	"sync"
	"time"

	"github.com/TwiN/logr"
	"github.com/gofiber/fiber/v2"
)

const (
	sessionCookieName = "gatus_panel_session"
	sessionDuration   = 7 * 24 * time.Hour

	// requestHeader must be sent with every request that changes something. Another website can't make a browser add
	// it, which protects against cross-site request forgery.
	requestHeader = "X-Gatus-Panel"

	maximumFailedLogins = 10
	failedLoginsWindow  = time.Minute
)

// guard keeps the sessions and the failed logins in memory. Sessions therefore survive a configuration reload, but not
// a restart.
type guard struct {
	mutex        sync.Mutex
	sessions     map[[32]byte]time.Time // hash of the token -> expiration
	failedLogins map[string][]time.Time // IP -> time of the recent failures
}

var defaultGuard = &guard{sessions: make(map[[32]byte]time.Time), failedLogins: make(map[string][]time.Time)}

// login returns a new session token if the password is right. blocked is true if there were too many failures.
func (g *guard) login(ip, password string) (token string, blocked bool) {
	g.mutex.Lock()
	defer g.mutex.Unlock()
	now := time.Now()
	for address, failures := range g.failedLogins {
		for len(failures) > 0 && now.Sub(failures[0]) > failedLoginsWindow {
			failures = failures[1:]
		}
		if g.failedLogins[address] = failures; len(failures) == 0 {
			delete(g.failedLogins, address)
		}
	}
	if len(g.failedLogins[ip]) >= maximumFailedLogins {
		return "", true
	}
	// Hashing first makes both values the same length, so that the comparison doesn't leak the length of the password
	expected, actual := sha256.Sum256([]byte(os.Getenv(PasswordEnvVar))), sha256.Sum256([]byte(password))
	if subtle.ConstantTimeCompare(expected[:], actual[:]) != 1 {
		g.failedLogins[ip] = append(g.failedLogins[ip], now)
		return "", false
	}
	for hash, expiration := range g.sessions {
		if now.After(expiration) {
			delete(g.sessions, hash)
		}
	}
	bytes := make([]byte, 32)
	_, _ = rand.Read(bytes) // never returns an error
	token = hex.EncodeToString(bytes)
	g.sessions[sha256.Sum256([]byte(token))] = now.Add(sessionDuration)
	return token, false
}

func (g *guard) logout(token string) {
	g.mutex.Lock()
	defer g.mutex.Unlock()
	delete(g.sessions, sha256.Sum256([]byte(token)))
}

func (g *guard) isAuthenticated(token string) bool {
	g.mutex.Lock()
	defer g.mutex.Unlock()
	expiration, exists := g.sessions[sha256.Sum256([]byte(token))]
	return exists && time.Now().Before(expiration)
}

func setSessionCookie(c *fiber.Ctx, token string, expires time.Time) {
	c.Cookie(&fiber.Cookie{
		Name:     sessionCookieName,
		Value:    token,
		Path:     "/api/panel",
		Expires:  expires,
		HTTPOnly: true,
		Secure:   c.Protocol() == "https",
		SameSite: fiber.CookieSameSiteStrictMode,
	})
}

func handleSession(c *fiber.Ctx) error {
	_, err := configDirectory()
	response := fiber.Map{"enabled": err == nil, "authenticated": err == nil && defaultGuard.isAuthenticated(c.Cookies(sessionCookieName))}
	if err != nil {
		response["reason"] = err.Error()
	}
	return c.JSON(response)
}

func handleLogin(c *fiber.Ctx) error {
	var body struct {
		Password string `json:"password"`
	}
	if err := c.BodyParser(&body); err != nil {
		return sendError(c, fiber.StatusBadRequest, "invalid request")
	}
	token, blocked := defaultGuard.login(c.IP(), body.Password)
	if blocked {
		return sendError(c, fiber.StatusTooManyRequests, "Too many wrong passwords. Wait a minute and try again.")
	}
	if len(token) == 0 {
		logr.Warnf("[panel.handleLogin] Wrong password from %s", c.IP())
		return sendError(c, fiber.StatusUnauthorized, "Wrong password")
	}
	setSessionCookie(c, token, time.Now().Add(sessionDuration))
	return c.SendStatus(fiber.StatusNoContent)
}

func handleLogout(c *fiber.Ctx) error {
	defaultGuard.logout(c.Cookies(sessionCookieName))
	setSessionCookie(c, "", time.Unix(0, 0))
	return c.SendStatus(fiber.StatusNoContent)
}

func requireEnabled(c *fiber.Ctx) error {
	c.Set(fiber.HeaderCacheControl, "no-store")
	if c.Method() != fiber.MethodGet && len(c.Get(requestHeader)) == 0 {
		return sendError(c, fiber.StatusForbidden, "missing header "+requestHeader)
	}
	if c.Path() != "/api/panel/session" && !Enabled() {
		return sendError(c, fiber.StatusNotFound, "the control panel is off")
	}
	return c.Next()
}

func requireSession(c *fiber.Ctx) error {
	if !defaultGuard.isAuthenticated(c.Cookies(sessionCookieName)) {
		return sendError(c, fiber.StatusUnauthorized, "Your session has expired, log in again")
	}
	return c.Next()
}

func sendError(c *fiber.Ctx, status int, message string) error {
	return c.Status(status).JSON(fiber.Map{"error": message})
}
