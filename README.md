# idp-redirect-server

A small Go HTTP service (Google Cloud Functions Gen2) that returns identity provider (Apple, Google) sign-in results to native apps.

- **Android**: receives the Sign in with Apple `form_post` callback and redirects it to the app with an `intent://` URL pinned to the app's package.
- **Editor / desktop** (e.g. Unity Editor, Standalone builds): serves browser login pages for Apple (Apple JS SDK) and Google (Google Identity Services) and hands the result to a local loopback listener (`http://127.0.0.1:{port}/callback`).

All routes are served from a single entry point, `idp-redirect-server`, and dispatched by sub-URI.

| Path                   | Method | Description                                                                 |
| ---------------------- | ------ | --------------------------------------------------------------------------- |
| `/apple-auth-redirect` | POST   | Apple `form_post` callback. 303 redirect to the Android app or loopback     |
| `/apple-auth-login`    | GET    | Apple JS SDK popup login page for Editor / desktop                          |
| `/google-auth-login`   | GET    | Google Identity Services (GIS) popup login page for Editor / desktop        |

> This service only relays results. It does **not** authenticate anyone. Your backend must verify the ID token's signature, `iss`, `aud`, `exp` and `nonce`.

---

## Features

- Receives `state`, `id_token`, `code` and `error` from Apple `form_post` requests (`user` is never forwarded)
- Validates the v1 `state` (size, encoding, version, random, port range)
- Accepts only Android package names as `applicationId`, so the redirect cannot be turned into an arbitrary web redirect
- Redirects success and error alike with `303 See Other`
- Redirects to `http://127.0.0.1:{port}/callback` when the state contains a `port` (Editor / desktop)
- Login pages forward success, cancellation and SDK failures to the loopback listener
- Sets `Cache-Control: no-store` on every response
- Logs field names, state errors and redirect targets only; tokens, codes and login hints are never logged

## Tech stack

- Go 1.27.3+
- [Functions Framework for Go](https://github.com/GoogleCloudPlatform/functions-framework-go)
- Google Cloud Functions Gen2 (HTTP trigger)

---

## API

### State format

A JSON object encoded as UTF-8 → Base64URL without padding, at most 512 characters.

Android:

```json
{"version":1,"applicationId":"com.example.app","random":"0123456789abcdef0123456789abcdef"}
```

Editor / desktop adds the local listener port:

```json
{"version":1,"applicationId":"com.example.app","random":"0123456789abcdef0123456789abcdef","port":51234}
```

- `version`: `1`
- `applicationId`: Android package name. Two or more dot-separated segments; each segment starts with a letter and contains only letters, digits and `_`. Not checked (and may be empty) when `port` is present, because desktop builds may have an empty or `-`-containing identifier.
- `random`: 32 lowercase hex characters
- `port`: optional, 1024–65535. When absent, the Android response is used.

### `POST /apple-auth-redirect`

Register this URL as the `redirect_uri` of the Apple authorize request. The client requests `response_type=code id_token` and `response_mode=form_post`.

#### Request (`application/x-www-form-urlencoded`)

| Field      | Type   | Description                              | Required |
| ---------- | ------ | ---------------------------------------- | -------- |
| `state`    | string | v1 state created by the client           | Yes      |
| `id_token` | string | Apple ID token (on success)              | No       |
| `code`     | string | Authorization code (on success)          | No       |
| `error`    | string | Apple error code (on failure / cancel)   | No       |

`user` is accepted but not forwarded. Query string values are ignored.

#### Response

- **Success or Apple error**: `303 See Other`
  ```
  Location: intent://callback?code=...&id_token=...&state=...#Intent;package=com.example.app;scheme=signinwithapple;end
  ```
  With `port` (Editor / desktop):
  ```
  Location: http://127.0.0.1:51234/callback?code=...&id_token=...&state=...
  ```
  Only non-empty fields among `state`, `id_token`, `code`, `error` are included. `state` is passed through unchanged.
- **Failure**:
  - `400` `invalid_state`: missing or malformed state, non-package-name `applicationId` (Android), or out-of-range port
  - `400` `invalid_request`: unparsable body
  - `405`: any method other than POST

The client's Android manifest must register the `signinwithapple://callback` scheme.

### `GET /apple-auth-login`

A login page the Editor / desktop client opens in the system browser. By convention the client derives it from its redirect URI (`.../apple-auth-redirect` → `.../apple-auth-login`).

#### Query

| Field       | Description                         | Required |
| ----------- | ----------------------------------- | -------- |
| `client_id` | Apple Services ID                   | Yes      |
| `state`     | v1 state; `port` is required        | Yes      |
| `nonce`     | Base64URL, 16–128 characters        | Yes      |

#### Response

- **Success**: `200` HTML (`Cache-Control: no-store`, `Referrer-Policy: no-referrer`)
  1. The user clicks "Sign in with Apple" (a user gesture avoids popup blockers).
  2. The page calls `AppleID.auth.init({ clientId, scope: '', redirectURI, state, nonce, usePopup: true })` and `AppleID.auth.signIn()`. `redirectURI` is the sibling path `apple-auth-redirect`.
  3. The result is sent to `http://127.0.0.1:{port}/callback?...`
     - Success: `state`, `id_token`, `code`
     - Failure / cancel: `state`, `error` (`user_cancelled_authorize`, `popup_closed_by_user`, ...)
  4. The page's "Cancel" button sends `state` and `error=user_cancelled_authorize` without opening the Apple popup.
- **Failure**:
  - `400` `invalid_state`: malformed state or missing `port`
  - `400` `invalid_request`: malformed `client_id` or `nonce`
  - `405`: any method other than GET

The popup result goes straight from the browser to the loopback listener, so it never reaches the server.
Register the server's domain under the Services ID **Domains** and `{base URL}/apple-auth-redirect` under **Return URLs**.

### `GET /google-auth-login`

A Google login page the Editor / desktop client opens in the system browser.

#### Query

| Field        | Description                                                   | Required |
| ------------ | ------------------------------------------------------------- | -------- |
| `client_id`  | Google OAuth Web client ID (`*.apps.googleusercontent.com`)   | Yes      |
| `state`      | v1 state; `port` is required                                  | Yes      |
| `nonce`      | Base64URL, 16–128 characters; returned as the `nonce` claim   | Yes      |
| `login_hint` | Account hint (e.g. email), at most 320 characters             | No       |

#### Response

- **Success**: `200` HTML
  1. Loads GIS (`https://accounts.google.com/gsi/client`) and renders the Google button with `ux_mode: 'popup'`.
  2. Sends the result to `http://127.0.0.1:{port}/callback?...`
     - Success: `state`, `credential` (ID token)
     - Cancel button: `state`, `error=cancel`
     - GIS load / init failure: `state`, `error=sdk_load_failed`
- **Failure**:
  - `400` `invalid_state`: malformed state or missing `port`
  - `400` `invalid_request`: malformed `client_id`, `nonce` or `login_hint`
  - `405`: any method other than GET

Headers:
- `Cross-Origin-Opener-Policy: same-origin-allow-popups`: required for the GIS popup to return its result to the page.
- `Referrer-Policy: strict-origin-when-cross-origin`: GIS checks the origin via Referer, so `no-referrer` cannot be used.

Add the server origin (no path, e.g. `https://<REGION>-<PROJECT_ID>.cloudfunctions.net`) to the Web client's **Authorized JavaScript origins**. No redirect URI is needed.

---

## Security notes

See [SECURITY.md](SECURITY.md) for how to report vulnerabilities and the full list of known risks. In short:

- `signinwithapple` is a shared scheme. The intent's `package=` pins the target app, but browsers that ignore `package=` may offer other apps.
- There is no `applicationId` allow list. Any well-formed package name is accepted, so a crafted login link can deliver a victim's token to an attacker's app. Add an allow list if your deployment needs one.
- Loopback redirects are fixed to `127.0.0.1`, but tokens appear in the loopback URL query (browser history) and another local process could take the port first.
- Always verify ID tokens on your backend.

---

## Local development

Environment variables (local only; deployment needs none):

| Variable          | Description                                   |
| ----------------- | --------------------------------------------- |
| `PORT`            | Listen port (default `8080`)                  |
| `LOCAL_ONLY`      | `true` binds to `127.0.0.1` only              |
| `FUNCTION_TARGET` | Entry point to serve: `idp-redirect-server`   |

```bash
FUNCTION_TARGET=idp-redirect-server LOCAL_ONLY=true go run ./cmd
# Serving on http://127.0.0.1:8080/idp-redirect-server
```

Apple redirect (Android):

```bash
STATE=$(printf '%s' '{"version":1,"applicationId":"com.example.app","random":"0123456789abcdef0123456789abcdef"}' | base64 | tr '+/' '-_' | tr -d '=')
curl -i -X POST -d "state=$STATE&code=x&id_token=y" localhost:8080/apple-auth-redirect
```

Add `"port":51234` to the state JSON to get `Location: http://127.0.0.1:51234/callback?...`.

Login pages (state with `port`):

```bash
STATE=$(printf '%s' '{"version":1,"applicationId":"com.example.app","random":"0123456789abcdef0123456789abcdef","port":51234}' | base64 | tr '+/' '-_' | tr -d '=')
NONCE=AbCdEfGhIjKlMnOpQrStUvWxYz0123456789-_abcde
open "http://localhost:8080/apple-auth-login?client_id=com.example.app.service&state=$STATE&nonce=$NONCE"
open "http://localhost:8080/google-auth-login?client_id=1234567890-abc.apps.googleusercontent.com&state=$STATE&nonce=$NONCE"
```

`localhost` is normally not a registered Apple domain or Google JavaScript origin, so real sign-in has to be tested on a deployed URL.

Tests:

```bash
go vet ./...
go test ./...
```

---

## Deployment

Deploy one Gen2 HTTP function. `--entry-point` must match the name registered in code.

```bash
gcloud functions deploy idp-redirect-server \
  --gen2 \
  --runtime go127 \
  --region <REGION> \
  --project <PROJECT_ID> \
  --trigger-http \
  --entry-point idp-redirect-server \
  --allow-unauthenticated
```

The base URL is `https://<REGION>-<PROJECT_ID>.cloudfunctions.net/<FUNCTION_NAME>`. Then register:

- Apple Return URL and the client redirect URI: `{base URL}/apple-auth-redirect`
- Apple Services ID Domains: the domain of the base URL (for `{base URL}/apple-auth-login`)
- Google Web client Authorized JavaScript origins: the origin of the base URL (for `{base URL}/google-auth-login`)

---

## License

[MIT](LICENSE)
