package function

import (
	"encoding/base64"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

const testApplicationID = "com.example.app"
const testRandom = "0123456789abcdef0123456789abcdef"

// makeState builds a state the same way the client does.
func makeState(json string) string {
	return base64.RawURLEncoding.EncodeToString([]byte(json))
}

func stateFor(applicationID string) string {
	return makeState(`{"version":1,"applicationId":"` + applicationID + `","random":"` + testRandom + `"}`)
}

func validState() string {
	return stateFor(testApplicationID)
}

func loopbackState(port string) string {
	return loopbackStateFor(testApplicationID, port)
}

func loopbackStateFor(applicationID, port string) string {
	return makeState(`{"version":1,"applicationId":"` + applicationID + `","random":"` + testRandom + `","port":` + port + `}`)
}

func intentURL(applicationID string, query url.Values) string {
	return "intent://callback?" + query.Encode() + "#Intent;package=" + applicationID + ";scheme=signinwithapple;end"
}

func post(form url.Values) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodPost, "/apple-auth-redirect", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rec := httptest.NewRecorder()
	AppleAuthRedirect(rec, req)
	return rec
}

func TestRedirectSuccess(t *testing.T) {
	state := validState()

	rec := post(url.Values{
		"state":    []string{state},
		"id_token": []string{"header.payload.sig"},
		"code":     []string{"c+/= &"},
		"user":     []string{`{"name":{}}`},
	})

	if rec.Code != http.StatusSeeOther {
		t.Fatalf("status = %d, want 303", rec.Code)
	}
	if got := rec.Header().Get("Cache-Control"); got != "no-store" {
		t.Errorf("Cache-Control = %q", got)
	}

	want := intentURL(testApplicationID, url.Values{
		"state":    []string{state},
		"id_token": []string{"header.payload.sig"},
		"code":     []string{"c+/= &"},
	})
	location := rec.Header().Get("Location")
	if location != want {
		t.Fatalf("Location = %q, want %q", location, want)
	}

	u, err := url.Parse(location)
	if err != nil {
		t.Fatal(err)
	}
	if u.Scheme != "intent" || u.Host != "callback" || u.Path != "" {
		t.Errorf("unexpected scheme/host/path: %q %q %q", u.Scheme, u.Host, u.Path)
	}
	if want := "Intent;package=" + testApplicationID + ";scheme=signinwithapple;end"; u.Fragment != want {
		t.Errorf("fragment = %q, want %q", u.Fragment, want)
	}
	if got := u.Query().Get("state"); got != state {
		t.Errorf("state not preserved: %q", got)
	}
	if u.Query().Has("user") {
		t.Error("user must not be forwarded")
	}
}

func TestRedirectAppleError(t *testing.T) {
	state := validState()

	rec := post(url.Values{"state": []string{state}, "error": []string{"user_cancelled_authorize"}})

	if rec.Code != http.StatusSeeOther {
		t.Fatalf("status = %d, want 303", rec.Code)
	}
	want := intentURL(testApplicationID, url.Values{
		"state": []string{state},
		"error": []string{"user_cancelled_authorize"},
	})
	if got := rec.Header().Get("Location"); got != want {
		t.Fatalf("Location = %q, want %q", got, want)
	}
}

func TestInvalidState(t *testing.T) {
	cases := map[string]string{
		"empty":         "",
		"not base64":    "!!!",
		"padded base64": validState() + "=",
		"not json":      makeState("not json"),
		"version 2":     makeState(`{"version":2,"applicationId":"` + testApplicationID + `","random":"` + testRandom + `"}`),
		"bad random":    makeState(`{"version":1,"applicationId":"` + testApplicationID + `","random":"0123456789ABCDEF0123456789ABCDEF"}`),
		"too long":      strings.Repeat("A", maxStateLength+1),
	}
	for _, id := range []string{"https://evil.com/#", "com", "1com.game", "com.game:x", "com..game", "", "com.game;S.browser_fallback_url=https://evil.com"} {
		cases["applicationId "+id] = stateFor(id)
	}

	for _, port := range []string{"80", "1023", "65536", "-1", `"8080"`} {
		cases["port "+port] = loopbackState(port)
	}

	for name, state := range cases {
		t.Run(name, func(t *testing.T) {
			rec := post(url.Values{"state": []string{state}, "code": []string{"c"}})
			if rec.Code != http.StatusBadRequest {
				t.Fatalf("status = %d, want 400", rec.Code)
			}
			if rec.Header().Get("Location") != "" {
				t.Error("must not redirect")
			}
		})
	}
}

func TestStateFromQueryIgnored(t *testing.T) {
	req := httptest.NewRequest(http.MethodPost, "/apple-auth-redirect?state="+validState(), strings.NewReader(""))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rec := httptest.NewRecorder()
	AppleAuthRedirect(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400", rec.Code)
	}
}

func TestMethodNotAllowed(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/apple-auth-redirect?state="+validState(), nil)
	rec := httptest.NewRecorder()
	AppleAuthRedirect(rec, req)

	if rec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("status = %d, want 405", rec.Code)
	}
}

func TestRedirectAnyPackageName(t *testing.T) {
	state := stateFor("com.example.puzzle")

	rec := post(url.Values{"state": []string{state}, "code": []string{"c"}})

	if rec.Code != http.StatusSeeOther {
		t.Fatalf("status = %d, want 303", rec.Code)
	}
	want := intentURL("com.example.puzzle", url.Values{"state": []string{state}, "code": []string{"c"}})
	if got := rec.Header().Get("Location"); got != want {
		t.Fatalf("Location = %q, want %q", got, want)
	}
}

func TestRedirectLoopback(t *testing.T) {
	state := loopbackState("51234")

	cases := map[string]url.Values{
		"success": {"state": []string{state}, "id_token": []string{"header.payload.sig"}, "code": []string{"c+/= &"}},
		"error":   {"state": []string{state}, "error": []string{"user_cancelled_authorize"}},
	}
	for name, forwarded := range cases {
		t.Run(name, func(t *testing.T) {
			form := url.Values{"user": []string{`{"name":{}}`}}
			for k, v := range forwarded {
				form[k] = v
			}

			rec := post(form)

			if rec.Code != http.StatusSeeOther {
				t.Fatalf("status = %d, want 303", rec.Code)
			}
			want := "http://127.0.0.1:51234/callback?" + forwarded.Encode()
			if got := rec.Header().Get("Location"); got != want {
				t.Fatalf("Location = %q, want %q", got, want)
			}
		})
	}
}

const testClientID = "com.example.app.service"
const testNonce = "AbCdEfGhIjKlMnOpQrStUvWxYz0123456789-_abcde"

func loginQuery(clientID, state, nonce string) string {
	return "/apple-auth-login?" + url.Values{
		"client_id": []string{clientID},
		"state":     []string{state},
		"nonce":     []string{nonce},
	}.Encode()
}

func getLogin(target string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodGet, target, nil)
	rec := httptest.NewRecorder()
	AppleLoginPage(rec, req)
	return rec
}

func TestLoginPage(t *testing.T) {
	state := loopbackState("51234")

	rec := getLogin(loginQuery(testClientID, state, testNonce))

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200: %s", rec.Code, rec.Body.String())
	}
	if got := rec.Header().Get("Content-Type"); !strings.HasPrefix(got, "text/html") {
		t.Errorf("Content-Type = %q", got)
	}
	if got := rec.Header().Get("Cache-Control"); got != "no-store" {
		t.Errorf("Cache-Control = %q", got)
	}
	if got := rec.Header().Get("Referrer-Policy"); got != "no-referrer" {
		t.Errorf("Referrer-Policy = %q", got)
	}
	body := rec.Body.String()
	for _, want := range []string{
		`var clientId = "` + testClientID + `"`,
		`var state = "` + state + `"`,
		`var nonce = "` + testNonce + `"`,
		`var port =  51234 `,
		"appleid.auth.js",
		"usePopup: true",
		`id="cancel"`,
		`error: "user_cancelled_authorize"`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("body missing %q", want)
		}
	}
}

func TestLoginPageInvalid(t *testing.T) {
	state := loopbackState("51234")
	cases := map[string]string{
		"no port":          loginQuery(testClientID, validState(), testNonce),
		"bad port":         loginQuery(testClientID, loopbackState("80"), testNonce),
		"bad state":        loginQuery(testClientID, "!!!", testNonce),
		"no state":         loginQuery(testClientID, "", testNonce),
		"no client_id":     loginQuery("", state, testNonce),
		"client_id inject": loginQuery(`x"</script><script>alert(1)</script>`, state, testNonce),
		"no nonce":         loginQuery(testClientID, state, ""),
		"short nonce":      loginQuery(testClientID, state, "abc"),
		"nonce inject":     loginQuery(testClientID, state, `aaaaaaaaaaaaaaaa"</script>`),
	}
	for name, target := range cases {
		t.Run(name, func(t *testing.T) {
			rec := getLogin(target)
			if rec.Code != http.StatusBadRequest {
				t.Fatalf("status = %d, want 400", rec.Code)
			}
		})
	}
}

func TestLoginMethodNotAllowed(t *testing.T) {
	req := httptest.NewRequest(http.MethodPost, loginQuery(testClientID, loopbackState("51234"), testNonce), nil)
	rec := httptest.NewRecorder()
	AppleLoginPage(rec, req)

	if rec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("status = %d, want 405", rec.Code)
	}
}

func TestRedirectServerRoutesAppleLogin(t *testing.T) {
	rec := serveRedirectServer(http.MethodGet, loginQuery(testClientID, loopbackState("51234"), testNonce), nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200 (AppleLoginPage via mux)", rec.Code)
	}
}

// Application.identifier is empty on Windows Standalone and macOS bundle IDs may contain '-'.
// Loopback does not use applicationId, so any format is accepted.
func TestLoopbackAnyApplicationID(t *testing.T) {
	for _, id := range []string{"", "com.example.my-game"} {
		t.Run("applicationId "+id, func(t *testing.T) {
			state := loopbackStateFor(id, "8250")

			rec := post(url.Values{"state": []string{state}, "error": []string{"user_cancelled_authorize"}})
			if rec.Code != http.StatusSeeOther {
				t.Fatalf("redirect status = %d, want 303", rec.Code)
			}
			want := "http://127.0.0.1:8250/callback?" + url.Values{"state": []string{state}, "error": []string{"user_cancelled_authorize"}}.Encode()
			if got := rec.Header().Get("Location"); got != want {
				t.Fatalf("Location = %q, want %q", got, want)
			}

			if rec := getLogin(loginQuery(testClientID, state, testNonce)); rec.Code != http.StatusOK {
				t.Fatalf("login status = %d, want 200", rec.Code)
			}
		})
	}
}

func serveRedirectServer(method, path string, body io.Reader) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, body)
	if body != nil {
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	}
	rec := httptest.NewRecorder()
	RedirectServer(rec, req)
	return rec
}

func TestRedirectServerRoutesApple(t *testing.T) {
	rec := serveRedirectServer(http.MethodGet, "/apple-auth-redirect", nil)
	if rec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("status = %d, want 405 (AppleAuthRedirect via mux)", rec.Code)
	}
}

func TestRedirectServerRoutesGoogleLogin(t *testing.T) {
	rec := serveRedirectServer(http.MethodGet, googleLoginQuery(testGoogleClientID, loopbackState("51234"), testNonce, ""), nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200 (GoogleLoginPage via mux)", rec.Code)
	}
}

func TestRedirectServerGoogleRedirectRemoved(t *testing.T) {
	rec := serveRedirectServer(http.MethodGet, "/google-auth-redirect", nil)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want 404", rec.Code)
	}
}

const testGoogleClientID = "1234567890-abcdefghijklmnop.apps.googleusercontent.com"

func googleLoginQuery(clientID, state, nonce, loginHint string) string {
	query := url.Values{
		"client_id": []string{clientID},
		"state":     []string{state},
		"nonce":     []string{nonce},
	}
	if loginHint != "" {
		query.Set("login_hint", loginHint)
	}
	return "/google-auth-login?" + query.Encode()
}

func getGoogleLogin(target string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodGet, target, nil)
	rec := httptest.NewRecorder()
	GoogleLoginPage(rec, req)
	return rec
}

func TestGoogleLoginPage(t *testing.T) {
	state := loopbackState("51234")

	rec := getGoogleLogin(googleLoginQuery(testGoogleClientID, state, testNonce, "user@example.com"))

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200: %s", rec.Code, rec.Body.String())
	}
	for header, want := range map[string]string{
		"Cache-Control":              "no-store",
		"Referrer-Policy":            "strict-origin-when-cross-origin",
		"Cross-Origin-Opener-Policy": "same-origin-allow-popups",
		"X-Frame-Options":            "DENY",
	} {
		if got := rec.Header().Get(header); got != want {
			t.Errorf("%s = %q, want %q", header, got, want)
		}
	}
	if got := rec.Header().Get("Content-Type"); !strings.HasPrefix(got, "text/html") {
		t.Errorf("Content-Type = %q", got)
	}
	body := rec.Body.String()
	for _, want := range []string{
		`var clientId = "` + testGoogleClientID + `"`,
		`var state = "` + state + `"`,
		`var nonce = "` + testNonce + `"`,
		`var loginHint = "user@example.com"`,
		`var port =  51234 `,
		"https://accounts.google.com/gsi/client",
		`ux_mode: "popup"`,
		`error: "cancel"`,
		`error: "sdk_load_failed"`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("body missing %q", want)
		}
	}
}

func TestGoogleLoginPageInvalid(t *testing.T) {
	state := loopbackState("51234")
	cases := map[string]string{
		"no port":          googleLoginQuery(testGoogleClientID, validState(), testNonce, ""),
		"bad state":        googleLoginQuery(testGoogleClientID, "!!!", testNonce, ""),
		"no client_id":     googleLoginQuery("", state, testNonce, ""),
		"apple client_id":  googleLoginQuery(testClientID, state, testNonce, ""),
		"client_id inject": googleLoginQuery(`1-a.apps.googleusercontent.com"</script>`, state, testNonce, ""),
		"no nonce":         googleLoginQuery(testGoogleClientID, state, "", ""),
		"long login_hint":  googleLoginQuery(testGoogleClientID, state, testNonce, strings.Repeat("a", maxLoginHintLength+1)),
	}
	for name, target := range cases {
		t.Run(name, func(t *testing.T) {
			if rec := getGoogleLogin(target); rec.Code != http.StatusBadRequest {
				t.Fatalf("status = %d, want 400", rec.Code)
			}
		})
	}
}

// html/template escapes login_hint as a JS string.
func TestGoogleLoginHintEscaped(t *testing.T) {
	rec := getGoogleLogin(googleLoginQuery(testGoogleClientID, loopbackState("51234"), testNonce, `"</script><script>alert(1)</script>`))

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	if strings.Contains(rec.Body.String(), "<script>alert(1)") {
		t.Fatal("login_hint not escaped")
	}
}

func TestGoogleLoginMethodNotAllowed(t *testing.T) {
	req := httptest.NewRequest(http.MethodPost, googleLoginQuery(testGoogleClientID, loopbackState("51234"), testNonce, ""), nil)
	rec := httptest.NewRecorder()
	GoogleLoginPage(rec, req)

	if rec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("status = %d, want 405", rec.Code)
	}
}

func TestRedirectServerUnknownPath404(t *testing.T) {
	rec := serveRedirectServer(http.MethodGet, "/unknown", nil)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want 404", rec.Code)
	}
}
