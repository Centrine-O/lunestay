# Lunestay (2025–2026)

A full-stack Airbnb-style marketplace for Kenya, built step by step to master
every layer of a real product. Guests search and book; hosts list places; money
moves in KES over M-Pesa and cards.

Stack: Next.js 16 • React 19 • Go 1.23 • PostgreSQL + PostGIS • Redis • MinIO •
Docker

## Google sign-in

Google is optional. With no credentials configured the API's Google routes
return `404 google_disabled` and the frontend hides the button, so the rest of
the app works without it.

To turn it on, create an OAuth client in the
[Google Cloud console](https://console.cloud.google.com/apis/credentials):

1. **APIs & Services → Credentials → Create credentials → OAuth client ID**
2. Application type: **Web application**
3. **Authorised JavaScript origins:** `http://localhost:3000`
   (production: `https://<your-domain>`)
4. **Authorised redirect URIs:**
   `http://localhost:3000/api/v1/auth/google/callback`
   (production: `https://<your-domain>/api/v1/auth/google/callback`)
5. Put the client ID and secret in `.env` as `GOOGLE_CLIENT_ID` and
   `GOOGLE_CLIENT_SECRET`.

Both redirect URIs point at the **frontend** origin, not the Go service: Next
proxies `/api/*` through to Go, so the browser only ever sees one origin and the
session cookie stays first-party.
