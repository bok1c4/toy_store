# toy_store

Toy shop web app: Go API, Next.js, PostgreSQL, Redis cache, Nginx, Docker Compose. University project.

`web` · `Go` `Next.js` `PostgreSQL` `Redis` · [bok1c4.com](https://bok1c4.com/#work)

> **Language** · [English](./README.md) · [Srpski (Serbian), longer earlier version](./README.sr.md)

## What it is

toy_store is a university project: an online toy shop where visitors browse a toy catalogue, and signed-in users keep a cart and a wishlist, check out, follow their orders and ask to cancel them. It runs as five Docker Compose services: a Go (Gin) API, a Next.js 14 frontend, PostgreSQL, Redis and Nginx. The shop does not own its toys. The catalogue comes from an external read-only API, [toy.pequla.com](https://toy.pequla.com/api), which the backend calls and caches in Redis. Payment goes through Stripe in test mode when a Stripe key is configured; without one, a mock payment creates the order directly. An admin panel lists orders and users, changes order statuses, answers cancellation requests and shows sales analytics. The interface is in Serbian and prices are in Serbian dinars (RSD).

<table>
  <tr>
    <th>Home Page</th>
    <th>Toys Catalog</th>
    <th>Admin Dashboard</th>
  </tr>
  <tr>
    <td>
      <img width="100%" alt="Home Page" src="https://github.com/user-attachments/assets/fb8f43a6-8e1e-4451-b503-f6769a772e0e" />
    </td>
    <td>
      <img width="100%" alt="Katalog igračaka" src="https://github.com/user-attachments/assets/8db81cc0-e15b-417c-98cc-5524aa66ca93" />
    </td>
    <td>
      <img width="100%" alt="Admin Dashboard" src="https://github.com/user-attachments/assets/8f8e4292-6c02-47d0-ac8b-dc77c36b36fd" />
    </td>
  </tr>
</table>

## How it works

### Components

```mermaid
flowchart LR
  B(["Browser"])
  subgraph DC["docker-compose.yml"]
    N["nginx :80<br/>reverse proxy, rate limits"]
    F["frontend :3000<br/>Next.js 14 App Router"]
    G["backend :8080<br/>Go 1.23, Gin"]
    P[("db<br/>PostgreSQL 16")]
    R[("redis<br/>Redis 7")]
  end
  T["toy.pequla.com/api<br/>toy catalogue (read-only)"]
  S["Stripe API<br/>test mode, optional"]

  B -- "/ (pages)" --> N
  B -- "/api/*" --> N
  N -- "/" --> F
  N -- "/api/*, /health" --> G
  F -- "home page data<br/>(server side)" --> G
  F -- "toy images (next/image)" --> T
  G -- "users, orders, cart, wishlist" --> P
  G -- "catalogue cache, refresh tokens" --> R
  G -- "GET toys, age groups, types" --> T
  G -- "PaymentIntents" --> S
  B -- "card details (Stripe.js)" --> S
```

| Part | Where | What it does |
|---|---|---|
| Nginx | [`nginx/nginx.conf`](nginx/nginx.conf) | The only published port (80). `/api/auth/` goes to the backend under the `auth_limit` zone (10 requests a minute per IP, burst 5). All other `/api/` routes go there under `api_limit` (200 a minute, burst 50). `/health` passes through with no limit, and `/` goes to Next.js with WebSocket upgrade headers. Upstreams keep 32 idle keepalive connections. |
| Backend | [`backend/`](backend/) | `main.go` loads the config, connects to PostgreSQL (pgx pool), runs the migrations, connects to Redis, then serves Gin on `:8080` and shuts down gracefully on SIGINT/SIGTERM. [`internal/router/router.go`](backend/internal/router/router.go) wires the routes; the code is split into `handlers` (HTTP only), `services` (rules) and `repository` (SQL only). |
| Frontend | [`frontend/src/app/`](frontend/src/app/) | Next.js App Router. The home page is a Server Component that fetches toys from `http://backend:8080` inside the Docker network (`INTERNAL_API_URL`). The interactive pages (catalogue, toy, cart, checkout, wishlist, profile, login, admin) are Client Components that call `/api` through Axios. Cart and wishlist state live in Zustand stores, forms are checked with Zod, and the UI uses Tailwind with shadcn/ui and a dark mode. |
| PostgreSQL | [`backend/migrations/`](backend/migrations/) | Five tables: `users`, `orders`, `order_items`, `cart_items` and `wishlist_items`. Toys are not stored. Schema and seed data: [docs/DATABASE.md](docs/DATABASE.md). |
| Redis | [`internal/services/toy_service.go`](backend/internal/services/toy_service.go), [`auth_service.go`](backend/internal/services/auth_service.go) | Two jobs: a cache in front of the catalogue API, and the list of refresh tokens that are still valid. Password-protected (`--requirepass`). |
| Catalogue API | `EXTERNAL_API_URL`, default `https://toy.pequla.com/api` | `/toy`, `/toy/:id`, `/toy/permalink/:slug`, `/age-group` and `/type`. The backend is the only caller of the API. Toy images (`/img/…`) are fetched by Next.js's image optimizer in the frontend container (`next.config.js` `remotePatterns`); the search box's `<img>` loads them directly in the browser. |
| Stripe | [`internal/services/payment_service.go`](backend/internal/services/payment_service.go), [`frontend/src/app/checkout/page.tsx`](frontend/src/app/checkout/page.tsx) | Test mode by default: used only when `STRIPE_SECRET_KEY` starts with `sk_test_` and the publishable key with `pk_test_`. Live keys (`sk_live_`, `pk_live_`) are ignored unless `PAYMENTS_LIVE=true`. |

Every route, with its auth and body, is listed in [docs/API.md](docs/API.md).

### Checkout with Stripe

```mermaid
sequenceDiagram
  autonumber
  participant U as Browser (checkout page)
  participant N as Nginx
  participant G as Go backend
  participant DB as PostgreSQL
  participant S as Stripe

  U->>N: POST /api/checkout/intent (Bearer token)
  N->>G: proxy
  G->>DB: SELECT cart_items for the user
  G->>S: create PaymentIntent (cart total × 100, currency rsd)
  S-->>G: client_secret, id
  G-->>U: client_secret, payment_intent_id, total_amount
  U->>S: stripe.confirmCardPayment(client_secret, card)
  S-->>U: paymentIntent (status succeeded)
  U->>N: POST /api/checkout/confirm {payment_intent_id, shipping_address}
  N->>G: proxy
  G->>S: retrieve PaymentIntent
  S-->>G: status = succeeded
  G->>DB: BEGIN, INSERT order (processing, paid), INSERT order_items from cart, DELETE cart, COMMIT
  G-->>U: 201 order
  U->>U: go to /checkout/success?order_id=…
```

The card number goes from Stripe.js to Stripe and never reaches the backend.
Without a `pk_test_` publishable key (or a `pk_live_` one with `PAYMENTS_LIVE=true`), the checkout page shows a mock form instead.
That form posts to `POST /api/checkout`, which simulates the payment (it can
be told to fail) and then runs the same transaction.

### Catalogue and cache

`ToyService` checks Redis before calling the catalogue API (cache-aside). A
Redis error on read counts as a miss, and an error on write is logged as a
warning, so the request still succeeds.

| Redis key | TTL | Holds |
|---|---|---|
| `toys:all` | 5 min | The whole catalogue, from `GET /toy` |
| `toys:filtered:<age_group>:<type>:<q>` | 5 min | One filtered list; filtering is done in Go on `toys:all` |
| `toy:<id>`, `toy:permalink:<slug>` | 5 min | One toy |
| `age-groups`, `toy-types` | 30 min | Filter options |
| `refresh:<user_id>:<jti>` | `JWT_REFRESH_TTL` (168 h) | A refresh token that has not been used or revoked |

`GET /api/toys` filters the whole list in memory and then returns one page
(`page`, `per_page`, `total`). The HTTP client times out after 10 seconds.

### Sign-in

- **Tokens.** Login returns an HS256 access token (15 min, `JWT_ACCESS_TTL`) carrying `user_id` and `role`, and a refresh token (7 days, `JWT_REFRESH_TTL`). Passwords are hashed with bcrypt at cost 12.
- **Refresh and logout.** Each refresh token is valid only while its Redis key exists. `POST /api/auth/refresh` deletes the old key and issues a new pair (rotation). Logout deletes the key. Access tokens are checked by signature and expiry only, so an access token keeps working until it expires, even after logout.
- **Browser.** The frontend keeps both tokens in `localStorage` and copies them into cookies (`max-age` 900 s). An Axios interceptor adds the access token, refreshes it before a request if it has expired, or after a 401, and retries.
- **Route guards.** Next.js `middleware.ts` guards only `/admin/*`: no valid token sends the browser to `/login`, and a non-admin role sends it to `/forbidden`. Other pages rely on the API's checks.
- **Roles.** The API guards `/api/admin/*` with `RequireAuth` and `RequireAdmin` on the route group, and every user route with `RequireAuth`.

## Design decisions

- **The backend is the only client of the catalogue API.** The old README gives three reasons: the browser never calls the external API directly, one Redis cache serves every user, and errors are turned into one set of messages in one place.
- **Orders copy what was bought.** `cart_items` and `order_items` store the toy's name, image and price at that moment. The API is not under the project's control, so prices can change and toys can disappear; the order history still shows what was paid.
- **Short access tokens, rotating refresh tokens in Redis.** A JWT cannot be revoked by itself. Keeping refresh tokens in Redis makes logout and rotation real, at the cost of one Redis lookup per refresh.
- **Stripe is optional, and test mode by default.** `NewPaymentService` turns Stripe on only for a test key (`sk_test_`), and the checkout page only for `pk_test_`. A live key is used only with `PAYMENTS_LIVE=true`, so a test deployment cannot charge a real card. Anything else falls back to the mock payment, so the project runs with no Stripe account *(inferred: so the course reviewer can run it with `.env.example` alone)*.
- **Rate limits in Nginx.** The old README's reason is that Nginx rejects excess requests before they reach Go. Register and login also have an in-process limit of 10 a minute (`ulule/limiter`, memory store).
- **Handler, service and repository layers.** Handlers touch HTTP, services hold the rules and return Go errors, and repositories hold the SQL. All SQL uses `$n` parameters.
- **Migrations at startup.** The backend applies `backend/migrations/` with golang-migrate before serving, so a fresh volume is ready (with seed data) after one `docker-compose up`.
- **UUID primary keys.** Order and user IDs cannot be guessed by counting. The old README gives this as the reason.
- **Server rendering only where it pays.** The home page renders on the server for its first paint; the interactive pages are client components *(the old README's reasoning: they need the Zustand stores anyway)*.
- **Amounts in whole dinars.** Toy prices from the API and the `NUMERIC(10,2)` columns are dinars. Stripe gets `amount × 100` in `rsd`.

## Running it

You need Docker with Compose. Nothing else is installed on the host.

```bash
git clone https://github.com/bok1c4/toy_store.git
cd toy_store
cp .env.example .env
# Replace the three <generate …> placeholders in .env:
#   DB_PASSWORD and REDIS_PASSWORD: openssl rand -hex 24
#   JWT_SECRET:                     openssl rand -hex 32
# Leave the Stripe keys empty for mock payments, or put in your own Stripe
# *test* keys (sk_test_…, pk_test_…). Live keys are ignored unless
# PAYMENTS_LIVE=true.
docker-compose up --build
```

The shop is at <http://localhost>. Startup order: `db` and `redis` become
healthy, then `backend` runs the migrations and passes its `/health` check,
then `frontend` starts, and `nginx` comes up last.

- **Accounts.** The seed migration creates one admin and one user, both on `@toystore.com`. Their demo sign-ins are in the header comment of [`backend/migrations/000006_seed_data.up.sql`](backend/migrations/000006_seed_data.up.sql). You can also register a new account on `/register`.
- **Stripe test mode.** Pay with Stripe's test card `4242 4242 4242 4242`, any future expiry date and any CVC. No money moves.
- **Stop or reset.** `docker-compose down` stops the stack. `docker-compose down -v` also deletes the database volume.

Useful commands:

```bash
docker-compose logs -f backend                       # structured request logs
docker-compose exec db psql -U toystore_user -d toystore
docker-compose exec redis redis-cli --pass "$(grep ^REDIS_PASSWORD= .env | cut -d= -f2)" --scan --pattern 'toy*'
```

To work outside Docker, run PostgreSQL 16 and Redis 7 locally. Then start the
backend with `DB_URL`, `REDIS_URL` and `JWT_SECRET` set: `cd backend && go run
./main.go` (it runs the migrations itself). Start the frontend with `cd
frontend && npm install && npm run dev` (port 3000). The frontend reads
`INTERNAL_API_URL` for the home page and `NEXT_PUBLIC_API_URL` for everything
else. More detail on the commands is in [CLAUDE.md](CLAUDE.md).

There are no automated tests and no CI workflow in the repository.
`go vet ./...`, `npx tsc --noEmit` and `npm run lint` are the available
checks.

## Scaling and next steps

These are proposals, not built.

- **Close the payment gaps first.**
  - `POST /api/checkout` creates a paid order with a mock payment even when Stripe is configured. It should exist only in mock mode.
  - `POST /api/checkout/confirm` checks that the PaymentIntent succeeded, but not that it was made for this user or this cart total. It also does not record the PaymentIntent, so one succeeded PaymentIntent can confirm more than one order. The fix: store its ID on the order with a unique constraint, and compare the amount and a `user_id` in its metadata.
- **Refunds.** Approving a cancellation sets `cancelled` but leaves `payment_status = 'paid'`, and analytics revenue counts all `paid` orders. A refund through Stripe, plus `refunded`, would keep revenue right.
- **Tests and CI.**
  - Service tests for checkout, cancellation and token rotation, with a PostgreSQL and Redis container.
  - A Playwright run of browse → cart → mock checkout.
  - A GitHub Actions workflow running `go vet`, the tests, `tsc` and `next lint`.
- **More than one backend.**
  - The API is stateless apart from PostgreSQL and Redis, so Nginx's `upstream backend` could list several replicas.
  - Two things would need to change first. The register/login limiter keeps its counts in process memory, so it would need its Redis store. Migrations run at every start, so they should move to a one-off job.
- **Catalogue cache.** Every distinct search string gets its own `toys:filtered:…` key. Filtering is already done in Go on `toys:all`, so caching only `toys:all` would bound Redis memory. Serving stale data while refreshing in the background would avoid a 10-second wait when the catalogue API is slow.
- **Production hardening.**
  - HTTPS in Nginx.
  - An origin allow-list instead of `Access-Control-Allow-Origin: *`.
  - Refresh tokens in an `HttpOnly` cookie instead of `localStorage`.
  - A short Redis denylist of access-token IDs, so logout ends the access token as well.
- **Deploy.** The five services fit a small VM or a managed container platform with managed PostgreSQL and Redis. Only Nginx needs a public port.

## License

The earlier README says MIT, "free for educational use". The repository has no `LICENSE` file yet.
