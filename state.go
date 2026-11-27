package function

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"regexp"
)

const (
	maxStateLength  = 512
	stateVersion    = 1
	minLoopbackPort = 1024
	maxLoopbackPort = 65535
)

var errStatePortRequired = errors.New("state port is required")

// Same format as the client's Guid.ToString("N").
var randomPattern = regexp.MustCompile(`^[0-9a-f]{32}$`)

// Android package name format. applicationId is placed verbatim in the intent's package=, so characters
// such as ';' or '=' could inject intent attributes like S.browser_fallback_url and redirect to the web.
// This check is mandatory.
var applicationIDPattern = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_]*(\.[A-Za-z][A-Za-z0-9_]*)+$`)

// Same format as the client's StatePayload / LoopbackStatePayload.
type statePayload struct {
	Version       int    `json:"version"`
	ApplicationID string `json:"applicationId"`
	Random        string `json:"random"`
	// Editor/desktop loopback listener port. Absent (0) in Android states.
	Port int `json:"port"`
}

// parseState decodes a Base64URL (unpadded) JSON state and validates its format.
func parseState(state string) (*statePayload, error) {
	if state == "" {
		return nil, errors.New("state is empty")
	}
	if len(state) > maxStateLength {
		return nil, errors.New("state is too long")
	}

	raw, err := base64.RawURLEncoding.DecodeString(state)
	if err != nil {
		return nil, errors.New("state is not base64url")
	}

	var payload statePayload
	if err := json.Unmarshal(raw, &payload); err != nil {
		return nil, errors.New("state is not json")
	}

	if payload.Version != stateVersion {
		return nil, errors.New("unsupported state version")
	}
	if !randomPattern.MatchString(payload.Random) {
		return nil, errors.New("invalid state random")
	}
	// applicationId is only used in the intent's package=. Loopback (Editor/desktop) skips the check because
	// Application.identifier is empty on Windows Standalone and macOS bundle IDs may contain '-'.
	if payload.Port == 0 && !applicationIDPattern.MatchString(payload.ApplicationID) {
		return nil, errors.New("invalid applicationId")
	}
	if payload.Port != 0 && (payload.Port < minLoopbackPort || payload.Port > maxLoopbackPort) {
		return nil, errors.New("invalid state port")
	}
	return &payload, nil
}
