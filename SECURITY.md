# Security Policy

## Reporting a vulnerability

Please do **not** open a public issue for security problems.
Report them privately through GitHub: **Security → Report a vulnerability** on this repository
([GitHub Security Advisories](https://docs.github.com/en/code-security/security-advisories/guidance-on-reporting-and-writing-information-about-vulnerabilities/privately-reporting-a-security-vulnerability)).

Include the affected endpoint, a description of the impact and steps to reproduce.
You should get a first response within a week.

## Scope

This service relays identity provider results to apps. It never decides whether a user is authenticated.
**Your backend must verify every ID token** (signature, `iss`, `aud`, `exp`, and `nonce`) before trusting it.

## Known risks

These are accepted by design. Reports that only restate them are out of scope, but ideas for mitigating them are welcome.

- **No `applicationId` allow list.** `/apple-auth-redirect` redirects to any well-formed Android package name taken from the client-generated state. A crafted login link can therefore deliver a victim's token to an attacker-controlled app. Deployments that serve a fixed set of apps should add an allow list.
- **Shared callback scheme.** `signinwithapple` is used by other apps too. The intent's `package=` pins the target app, but browsers that ignore `package=` may offer other apps that registered the same scheme.
- **Loopback exposure.** Editor / desktop results are sent to `http://127.0.0.1:{port}/callback` with tokens in the query string. They may remain in browser history, and another process on the same machine could bind the port first.
- **State is not signed.** The server only validates the state format. Clients must compare the returned `state` (and the ID token `nonce`) with the values they generated.

## Hardening already in place

- `applicationId` must match the Android package name format, which prevents injecting intent attributes such as `S.browser_fallback_url`.
- Loopback redirects are fixed to host `127.0.0.1` and ports 1024–65535.
- Request bodies are limited to 64 KiB and state to 512 characters.
- Responses use `Cache-Control: no-store`; login pages set `X-Frame-Options: DENY`.
- Logs contain field names and validation errors only, never tokens, authorization codes, or login hints.
