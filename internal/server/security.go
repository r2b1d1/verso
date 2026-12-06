package server

import (
	"crypto/rand"
	"crypto/subtle"
	"net/http"
	"strings"
	"sync"
)

const writeHeader = "X-Verso"

// auth turns the single-use launch code into a session cookie.
type auth struct {
	cookie  string // cookie name, unique per port
	session string
	secure  bool // the browser may send the cookie over HTTPS only

	mu   sync.Mutex
	code string // empty once used
}

func newAuth(cookie string, secure bool) *auth {
	return &auth{cookie: cookie, secure: secure, session: rand.Text(), code: rand.Text()}
}

func (a *auth) launchCode() string {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.code
}

// redeem consumes the launch code. A wrong guess does not use it up.
func (a *auth) redeem(code string) bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.code == "" || !equal(code, a.code) {
		return false
	}
	a.code = ""
	return true
}

func (a *auth) sessionCookie() *http.Cookie {
	return &http.Cookie{
		Name:     a.cookie,
		Value:    a.session,
		Path:     "/",
		HttpOnly: true,
		Secure:   a.secure,
		SameSite: http.SameSiteStrictMode,
	}
}

func (a *auth) valid(r *http.Request) bool {
	c, err := r.Cookie(a.cookie)
	return err == nil && equal(c.Value, a.session)
}

func equal(a, b string) bool {
	return subtle.ConstantTimeCompare([]byte(a), []byte(b)) == 1
}

// guard applies the checks and headers common to every request.
func (s *Server) guard(next http.Handler) http.Handler {
	imgSrc := "'self' data:"
	if s.remoteImages {
		imgSrc += " https: http:"
	}
	// WebAssembly is needed by the diagram layout engine; JavaScript eval stays off.
	csp := "default-src 'self'; script-src 'self' 'wasm-unsafe-eval'; style-src 'self' 'unsafe-inline'; font-src 'self' data:; img-src " + imgSrc +
		"; object-src 'none'; base-uri 'none'; frame-ancestors 'none'; form-action 'self'"

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("Content-Security-Policy", csp)
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Referrer-Policy", "no-referrer")
		h.Set("Cross-Origin-Resource-Policy", "same-origin")

		// Another Host means DNS rebinding.
		if r.Host != s.host {
			because(r, "the request names the host "+r.Host+", not "+s.host+" (another site pointing at verso, or a proxy without --public-url)")
			fail(w, http.StatusForbidden, "forbidden")
			return
		}
		if strings.HasPrefix(r.URL.Path, "/api/") {
			h.Set("Cache-Control", "no-store")
			// Other ports on 127.0.0.1 count as same-site and get the cookie.
			if site := r.Header.Get("Sec-Fetch-Site"); site != "" && site != "same-origin" && site != "none" {
				because(r, "the request comes from another site ("+site+"), which is not allowed")
				fail(w, http.StatusForbidden, "forbidden")
				return
			}
			if r.Method != http.MethodGet && r.Method != http.MethodHead && !s.trustedWrite(r) {
				because(r, "a change must come from verso's own page (its Origin, X-Requested-With and JSON content type); it did not")
				fail(w, http.StatusForbidden, "forbidden")
				return
			}
		}
		next.ServeHTTP(w, r)
	})
}

// trustedWrite reports whether a state-changing request comes from our own page.
func (s *Server) trustedWrite(r *http.Request) bool {
	return r.Header.Get("Origin") == s.origin &&
		r.Header.Get(writeHeader) == "1" &&
		r.Header.Get("Content-Type") == "application/json"
}

func (s *Server) authed(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !s.auth.valid(r) {
			because(r, "not signed in: open the address verso printed, which signs a browser in once")
			fail(w, http.StatusUnauthorized, "unauthorized")
			return
		}
		next(w, r)
	}
}
