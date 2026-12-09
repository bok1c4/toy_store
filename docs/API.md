# API reference

Every route is registered in
[`backend/internal/router/router.go`](../backend/internal/router/router.go).
Through Nginx, the routes are served at `http://localhost/api/...`. The
backend container listens on `:8080` inside the Docker network.

- **Auth**: *bearer* means the route needs `Authorization: Bearer <access
  token>`. *admin* means the token's `role` claim must also be `admin`
  (`RequireAdmin` in `internal/auth/middleware.go`). A missing or bad token
  returns 401. A non-admin token on an admin route returns 403.
- **Bodies**: JSON. Request structs are checked with `go-playground/validator`
  tags (`internal/models/`). A failed check returns 400 with
  `code: "VALIDATION_ERROR"` and, where available, a `field_errors` map.
- **Errors**: `{"error": "<message>", "code": "<CODE>"}`.

## Health

| Method | Path | Auth | Notes |
|---|---|---|---|
| GET | `/health` | — | `{"status":"ok"}`. Docker Compose's health check for the backend calls it. |
| GET | `/api/health` | — | Same answer. Nginx rewrites `/api/health` to `/health`. |

## Auth: `/api/auth`

| Method | Path | Auth | Body | Notes |
|---|---|---|---|---|
| POST | `/register` | — | `username` (3–50), `email`, `password` (min 8) | Creates a `user` with a bcrypt (cost 12) hash. 409 if the email or username is taken. |
| POST | `/login` | — | `email`, `password` | Returns `access_token`, `refresh_token` and the user. Stores the refresh token's ID in Redis as `refresh:<user_id>:<jti>`. |
| POST | `/refresh` | — | `refresh_token` | Rotation: deletes the old Redis key and returns a new pair. 401 if the key is gone. |
| POST | `/logout` | bearer | `refresh_token` | Deletes the refresh token's Redis key. |

`/register` and `/login` also pass through an in-process limiter of 10
requests a minute (`ulule/limiter`, memory store). Nginx applies its own
`auth_limit` zone to the whole `/api/auth/` prefix (see the README).

## Toys: `/api/toys` (public)

| Method | Path | Query | Notes |
|---|---|---|---|
| GET | `` | `age_group`, `type`, `q`, `page` (default 1), `per_page` (default 20) | Filters the cached catalogue in memory, then returns one page: `{data, total, page, per_page}`. `q` matches the name or description, case-insensitively. 503 `TOY_SERVICE_UNAVAILABLE` if the catalogue cannot be loaded. |
| GET | `/suggest` | `q`, `limit` (1–20, default 5) | Autocomplete: `id`, `name`, `type`, `image`, `slug`. |
| GET | `/age-groups` | — | From the external API, cached 30 min. |
| GET | `/types` | — | From the external API, cached 30 min. |
| GET | `/permalink/:slug` | — | One toy by slug. |
| GET | `/:id` | — | One toy by numeric ID. |

A toy is `{toyId, name, description, imageUrl, price, ageGroup, type,
permalink}`. A relative `imageUrl` from the external API is made absolute
against the API's host.

## Profile and orders: `/api/user` (bearer)

| Method | Path | Body / query | Notes |
|---|---|---|---|
| GET | `/profile` | — | |
| PUT | `/profile` | `username` (3–50), `address`, `avatar_url`, all optional | |
| PUT | `/password` | `current_password`, `new_password` (min 8) | |
| GET | `/orders` | `page`, `per_page` (≤ 100, default 10) | The caller's orders. |
| GET | `/orders/:id` | — | 404 unless the order belongs to the caller. |
| POST | `/orders/:id/cancel` | `reason` (max 500) | Only for `pending` or `processing` orders, once. 400 `CANCELLATION_NOT_ALLOWED`, 409 `ALREADY_REQUESTED`. |

## Cart: `/api/cart` (bearer)

| Method | Path | Body | Notes |
|---|---|---|---|
| GET | `` | — | Items with current toy details and a `subtotal` computed from the stored prices. |
| POST | `` | `toy_id`, `quantity` (≥ 1) | Looks the toy up through the catalogue and stores its name, image and price. Adds to the quantity if the toy is already in the cart. |
| PUT | `/:item_id` | `quantity` (≥ 1) | |
| DELETE | `/:item_id` | — | |
| DELETE | `` | — | Empties the cart. |

## Wishlist: `/api/wishlist` (bearer)

| Method | Path | Body | Notes |
|---|---|---|---|
| GET | `` | — | |
| POST | `` | `toy_id` | |
| DELETE | `/:toy_id` | — | |
| GET | `/check/:toy_id` | — | Whether the toy is on the caller's wishlist. |

## Checkout: `/api/checkout` (bearer)

| Method | Path | Body / query | Notes |
|---|---|---|---|
| POST | `` | `shipping_address`, `simulate_failure` (optional) | Mock payment. With `simulate_failure: true` it returns 402 `PAYMENT_FAILED`; otherwise it creates the order. The frontend uses this route when no Stripe publishable key is set. |
| POST | `/intent` | — | Creates a Stripe PaymentIntent for the cart total, in RSD × 100. Returns `client_secret`, `payment_intent_id` and `total_amount`. 409 `STRIPE_DISABLED` in mock mode. |
| POST | `/confirm` | `payment_intent_id`, `shipping_address` | Creates the order if Stripe reports the PaymentIntent as `succeeded`. In mock mode (no test key, or a live key without `PAYMENTS_LIVE=true`), the check always passes. |
| GET | `/simulate` | `amount`, `fail` | Returns a mock payment result. Creates nothing. |

Both order-creating routes run one transaction: they insert the order, insert
its items copied from the cart, and delete the cart. The order is created as
`processing` / `paid`. The shipping address is then saved to the user's
profile.

## Stripe webhook

| Method | Path | Auth | Notes |
|---|---|---|---|
| POST | `/api/webhook/stripe` | Stripe signature | Needs a `Stripe-Signature` header. The signature is verified only when Stripe is enabled and `STRIPE_WEBHOOK_SECRET` is set. Logs `payment_intent.succeeded` and `payment_intent.payment_failed` and changes no data. Returns 200 for any event that parses. |

## Admin: `/api/admin` (admin)

| Method | Path | Body / query | Notes |
|---|---|---|---|
| GET | `/analytics` | — | Users, orders and revenue (the sum of `paid` orders); orders and revenue per day for the last 30 days; the top 10 toys. |
| GET | `/orders` | `status`, `page`, `per_page` | |
| PUT | `/orders/:id` | `status` (`pending`, `processing`, `shipped`, `delivered` or `cancelled`) | Sets any status. |
| GET | `/users` | `page`, `per_page` | |
| GET | `/users/:id` | — | With the user's order count. |
| PUT | `/users/:id` | `is_active`, `role` (`user` or `admin`) | |
| GET | `/cancellation-requests` | `page`, `per_page` | Requests that have no answer yet. |
| PUT | `/cancellation-requests/:id/approve` | `response` | Sets the order to `cancelled`. |
| PUT | `/cancellation-requests/:id/decline` | `response` | Leaves the status unchanged. |

## Example

```bash
# Log in with a seeded account (the sign-ins are in the header comment of
# backend/migrations/000006_seed_data.up.sql), then read the cart.
TOKEN=$(curl -s http://localhost/api/auth/login \
  -H 'Content-Type: application/json' \
  -d '{"email":"<email>","password":"<password>"}' | jq -r .data.access_token)

curl -s http://localhost/api/cart -H "Authorization: Bearer $TOKEN"

# Public: second page of toys matching "auto", 12 per page.
curl -s 'http://localhost/api/toys?q=auto&page=2&per_page=12'
```
