# It's a Plan

Single-user app on macbook16 at `https://plan.2kb.zip`.

| Piece | Where |
| --- | --- |
| Jobs | `jobs/knowledge/itsaplan.hcl` and `itsaplan-migrate.hcl`, pinned `2.0.0` |
| Ingress | Cloudflare proxy -> Ho Traefik -> macbook16 Tailscale `:8084` web, `:8085` API |
| Route | `config/traefik/dynamic/itsaplan.yaml`; public API path `/api` has that prefix stripped |
| Data | Ho Postgres role/database `itsaplan`, RustFS bucket `itsaplan`; no app state on macbook16 |
| Secrets | `nomad/jobs/itsaplan` and `nomad/jobs/itsaplan-migrate` from SOPS `ITSAPLAN_*` |
| Auth | PocketID OIDC `https://id.2kb.zip`; callback `https://plan.2kb.zip/api/api/auth/oauth2/callback/oidc`; local passkey break-glass |

- Keep API, worker, web, and migrate on the same release. Run `itsaplan-migrate` after an
  encrypted `pg_dump` before deploying a new release; app tasks do not migrate on start.
- `APP_ENCRYPTION_KEY` must never change after first start. OIDC credentials live in the
  app DB, not SOPS. PocketID client is restricted to group `itsaplan-users`.
- Owner account uses the PocketID admin email; local password is `ITSAPLAN_OWNER_PASSWORD`
  in SOPS. Keep email/password sign-in on until a PocketID passkey sign-in is verified,
  then disable it and keep a local passkey as break-glass.
- Registration, public links, native bot, agents, and sharing stay off.
- Back up Ho Postgres and RustFS bucket together. macbook16 or Ho outage takes the app
  offline; data remains on Ho.
