---
name: shared-preview-login
description: Create a dummy Handlat account with Playwright and leave the shared integrated browser signed in.
---

# Shared Preview Login

Use this when asked to create a local dummy account and leave the shared integrated browser signed in.

1. Use the live local app origin for both Playwright and the shared browser. In this repo the full app is normally `http://localhost:8080`; the Vite-only port does not serve the API. Check the browser preview status before using its controls.
2. Run a one-off Playwright flow against the live app with `context.credentials.install()` before clicking **Create Account**. The checked-in `create-account.spec.ts` uses an in-memory backend through its default webServer config, so it does not create an account in the persistent local database. Use a temporary spec/config for the live server and remove them afterward.
3. Capture the resulting `laga_session` cookie from Playwright without printing it. Keep it in a mode-`0600` temporary file. The Playwright virtual authenticator is separate from the shared browser.
4. Transfer only the session to the integrated browser using a short-lived local HTTP helper. Have the helper read the cookie file and return `Set-Cookie` for the app host with `Path=/; HttpOnly; Secure; SameSite=Strict`, CORS `Access-Control-Allow-Origin` set to the exact app origin, and `Access-Control-Allow-Credentials: true`. From the preview page, call the helper with `fetch(..., { credentials: 'include' })`. Never put the cookie in tool arguments, console output, or chat.
5. Verify the shared browser gets `200` from `/api/auth/me`, navigate it to `/user`, and confirm the generated username is visible. Remove the temporary spec, config, helper, and cookie file. Leave the local app servers and preview open.

Tell the user the account is signed in in the shared browser. The passkey's private key remains in Playwright's temporary authenticator, so the browser session lasts until logout or expiry, but the shared browser cannot use that passkey to sign in again.
