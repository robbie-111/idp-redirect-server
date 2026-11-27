package function

import (
	"log"
	"net/http"
	"net/url"
	"strconv"
)

// Shared callback scheme registered in the client manifest. The target app is pinned by the intent's package=.
const callbackScheme = "signinwithapple"

// Apple form_post fields forwarded to the app (user is not forwarded).
var forwardedFields = []string{"state", "id_token", "code", "error"}

// AppleAuthRedirect redirects the Apple form_post result with 303 to
// intent://callback?...#Intent;package={applicationId};scheme=signinwithapple;end.
// If the state has a port (Editor/desktop), it redirects to http://127.0.0.1:{port}/callback?... instead.
// applicationId comes from the client-generated state (no allow list; only the package name format is checked).
func AppleAuthRedirect(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	log.Printf("[appleAuthRedirect] %s %s content_type=%s", r.Method, r.RemoteAddr, r.Header.Get("Content-Type"))

	if r.Method != http.MethodPost {
		http.Error(w, "method_not_allowed", http.StatusMethodNotAllowed)
		return
	}

	r.Body = http.MaxBytesReader(w, r.Body, maxBodyBytes)
	if err := r.ParseForm(); err != nil {
		log.Printf("[appleAuthRedirect] Invalid form: %v", err)
		http.Error(w, "invalid_request", http.StatusBadRequest)
		return
	}
	log.Printf("[appleAuthRedirect] Received request: fields=%q", fieldNames(r.PostForm))

	state := r.PostFormValue("state")
	payload, err := parseState(state)
	if err != nil {
		log.Printf("[appleAuthRedirect] Invalid state: length=%d err=%v", len(state), err)
		http.Error(w, "invalid_state", http.StatusBadRequest)
		return
	}

	query := url.Values{}
	for _, field := range forwardedFields {
		if v := r.PostFormValue(field); v != "" {
			query.Set(field, v)
		}
	}

	// query.Encode() percent-encodes '#' ';' '=' '&', so values cannot leak into the intent syntax.
	location := "intent://callback?" + query.Encode() +
		"#Intent;package=" + payload.ApplicationID + ";scheme=" + callbackScheme + ";end"
	if payload.Port != 0 {
		// Editor/desktop: send to the client's loopback listener. The host is fixed to 127.0.0.1.
		location = "http://127.0.0.1:" + strconv.Itoa(payload.Port) + "/callback?" + query.Encode()
		log.Printf("[appleAuthRedirect] Redirecting to loopback: port=%d fields=%q", payload.Port, fieldNames(query))
	} else {
		log.Printf("[appleAuthRedirect] Redirecting to app: applicationId=%q fields=%q", payload.ApplicationID, fieldNames(query))
	}

	http.Redirect(w, r, location, http.StatusSeeOther)
}
