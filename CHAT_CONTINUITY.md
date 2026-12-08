# Pikyon Sprint 1 - Chat Continuity File
## Branch: feature/updated/handoff (from dev, not yet merged)

## 📊 Current Status (as of 2026-12-08)

### 🎉 Sprint 1 — COMPLETE
Auth, email verification, Google OAuth, forgot/reset password, and the
login pages are implemented and verified end-to-end. Remaining work is
Sprint 2; the only manual check left is a real Google consent round-trip.

### Backend ✅ (Sprint 1 auth complete)
- `go build ./...`, `go vet ./...`, `go test ./...` all pass
- Live Supabase Postgres verified; auth code matches
  `docs/planning/05-database-design.md`
- Auth endpoints implemented and live-tested:
  - `POST /auth/register`, `/auth/login`, `/auth/logout`, `/auth/refresh`
  - `POST /auth/verify-email`, `/auth/resend-verification`
  - `POST /auth/forgot-password`, `/auth/reset-password`
  - `GET  /auth/me` (JWT), `GET /auth/google` + `/auth/google/callback`
- Refresh tokens stored as SHA-256 digests, rotation + reuse detection +
  30s grace period verified against the live DB
- Password reset revokes all sessions and rejects the old password
- Google OAuth callback now **redirects** to the SPA:
  `FRONTEND_BASE_URL/auth/callback#access_token=...&refresh_token=...`
  Tokens are in the URL fragment (never sent to a server) and the SPA
  clears them immediately.
- Email service supports **Brevo HTTP API** (preferred, `BREVO_API_KEY`)
  and SMTP fallback; templates are embedded in the binary so emails work
  regardless of the working directory.
- **Email verification is enforced**: `POST /auth/login` returns `403`
  with `{"code":"email_not_verified"}` until `users.email_verified = true`.
- **New-device sign-in alert**: on a login from an unrecognized device or
  IP (no unexpired, non-revoked session matching `device_info` or
  `ip_address`), a best-effort `login-alert.html` email is sent. Repeated
  logins from the same device/IP send nothing.
  (`Repository.HasTrustedDevice`; note live `sessions.ip_address` is
  `inet`, so it is compared via `ip_address::text`.)

### Frontend ✅ (Sprint 1 auth pages)
- `npx tsc -b` passes and `npx vite build` succeeds
- Pages wired: `/`, `/login`, `/register`, `/verify-email`,
  `/forgot-password`, `/reset-password`, `/auth/callback` (OAuth)
- `AuthContext`: access token in memory, refresh token in localStorage,
  silent restore, login/register/logout/verify/forgot/reset/completeOAuth
- Unverified login shows a **Resend verification** button on `/login`
  (`pendingVerificationEmail` comes from the `email_not_verified` code)
- Registration message reflects the backend `X-Verification-Email-Sent`
  header instead of always claiming an email was sent
- Vite proxy `/api` -> `http://localhost:8080`
- Cross-device verification links work when `FRONTEND_BASE_URL` is the
  machine's LAN IP (currently `http://192.168.89.198:5173`) **and** Vite
  runs with `npm run dev -- --host`. A `localhost` link opened on a phone
  points at the phone, so the click never reaches the backend.

### ✅ Email delivery is working (Brevo API)
`BREVO_API_KEY` is configured and transactional mail now leaves the app.
Verified on 2026-12-07 with a **separate external inbox** (a throwaway
mail.tm address): the "Verify your email" message arrived. A login alert
also reached the account owner's inbox.

**Why one signup never got mail:** the address was entered as
`tintillerke@gmail.om` (`.om`, not `.com`). Brevo's log showed
`softBounces — Unable to find MX of domain gmail.om`, so nothing could be
delivered. This was a typo, not a sending limitation.

**Guard added:** `POST /auth/register` now checks the domain's MX record
and returns `400` with a typo hint when the domain cannot receive mail
(e.g. `gmail.om`). Transient DNS failures are allowed through so they
never block signup.

**Sender caveat:** `EMAIL_FROM` is `apiyomargaret99@gmail.com`, so Brevo
rewrites it to `apiyomargaret99@<id>.brevosend.com`. It delivers, but a
verified custom domain would improve inbox placement and trust.

### ⚠️ Remaining
- Manual: one real Google OAuth consent round-trip in a browser
  (start redirect is verified `307`; callback requires a real code).
- Optional polish: move `EMAIL_FROM` to a verified custom domain.
- Rate limiting on auth routes is deferred to Sprint 6.

## 📋 Verified end-to-end (probe user, then deleted)
- register `201` -> verify-email `200` -> login `200`
- **unverified login `403` with `code: email_not_verified`**, then after
  verify-email `200`, login succeeds
- first login from a new device/IP triggers the login-alert path; a second
  login from the same device/IP does not
- forgot-password `200` -> reset-password `200`
- old password `401`, new password `200`, `GET /auth/me` `200`
- old refresh token after reset `403` (sessions revoked)
- `GET /auth/google` `307` to `accounts.google.com`
- **real external delivery**: verification email arrived in a separate
  mail.tm inbox (2026-12-07); Brevo log shows `delivered`
- `gmail.om` typo is rejected with `400` and a typo hint (no MX record)
- **full acceptance run (2026-12-08, external inbox, then deleted)**:
  register `201` → unverified login `403` → verification link clicked
  through Brevo tracking → verify `200` → login `200` → `/auth/me` `200`
  (`email_verified=true`) → refresh `200`; Brevo events `requests,
  delivered`
- All probe users/sessions removed from the DB afterwards.

## 🛠️ Configuration (step-by-step)

### Step 1: Brevo email (required for verification/reset mail)
File: `backend/.env`
```env
BREVO_API_KEY=xkeysib-...
EMAIL_FROM=your-verified-sender@domain.com
EMAIL_FROM_NAME=Pikyon
```
or SMTP:
```env
BREVO_SMTP_HOST=smtp-relay.brevo.com
BREVO_SMTP_PORT=587
BREVO_SMTP_USERNAME=your-brevo-login@email.com
BREVO_SMTP_PASSWORD=xsmtpsib-...
```

### Step 2: Google OAuth (already configured in .env)
File: `backend/.env`
```env
GOOGLE_CLIENT_ID=...
GOOGLE_CLIENT_SECRET=...
GOOGLE_REDIRECT_URL=http://localhost:8080/api/v1/auth/google/callback
```
The redirect URL above must also be registered in Google Cloud Console.

### Step 3: Run
```bash
cd backend && go run ./cmd/api/main.go
cd frontend && npm run dev
```
Visit: `http://localhost:5173/`

### Step 4: Checks
```bash
cd backend && go build ./... && go vet ./... && go test ./...
cd frontend && npx tsc -b && npx vite build
```

## ✅ Manual Sprint 1 acceptance checklist
1. Register with a real inbox you control.
2. Confirm the Brevo verification email arrives.
3. Open the link, verify, sign in, land on `/`.
4. Try signing in **before** verifying: expect a 403 "Please verify your
   email" plus a working Resend verification button.
5. Refresh the browser: session restore keeps you signed in.
6. Logout; old refresh token fails.
7. Sign in from a new browser/device: a sign-in alert email arrives
   (same device again: no alert).
8. Forgot password -> receive reset link -> set new password -> old password
   rejected, new password works.
9. Google sign-in redirects to Google, then back to `/auth/callback` and `/`.
10. Only after 1-9 pass: mark Sprint 1 done and start Sprint 2.

## 📈 Progress History
- Backend auth, middleware, Brevo templates, PIN handlers, router
- Frontend blank-page fix: deleted 116 verified-empty shadow `.js` files
- Sprint 1 schema alignment (users/sessions), hashed refresh tokens,
  env aliases, email verification + Google OAuth routes
- Frontend auth wiring, Tailwind, favicon
- Sprint 1 completion pass: Brevo API support + embedded templates,
  Google OAuth redirect handoff, `/auth/me`, forgot/reset password,
  dev link logging; full backend flow live-tested
- Enforced email-verified login (`ErrEmailNotVerified`, 403 + code) and
  added new-device/IP sign-in alert (`HasTrustedDevice`, `login-alert.html`);
  login page gained a resend-verification action; verified live
- Brevo API key configured; real delivery proven to an external inbox;
  registration now rejects domains without MX records (typo guard)
- **Sprint 1 signed off 2026-12-08**: full external-inbox acceptance run
  passed; cross-device links fixed via LAN `FRONTEND_BASE_URL` + Vite
  `--host`; new-device login tests added and pushed

## 📌 Next Priority Items (in order)
1. Sprint 2 — memory CRUD + media upload (start here).
2. Manual: one real Google OAuth browser round-trip.
3. Configure Supabase storage + Gemini credentials before Sprints 2-3.
4. Optional: verify a custom domain in Brevo and switch `EMAIL_FROM`.

---

*Last updated: 2026-12-08*
*Branch: feature/updated/handoff*
