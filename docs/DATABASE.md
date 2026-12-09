# Database

The schema is built by the six numbered migrations in
[`backend/migrations/`](../backend/migrations/). The backend applies them with
`golang-migrate` every time it starts (`runMigrations` in
[`backend/main.go`](../backend/main.go)), so a fresh volume ends up with all six.
golang-migrate records the applied version in its `schema_migrations` table.

Toys are not stored here. The catalogue comes from the external API (see the
README), so `toy_id` columns are plain integers with no foreign key. They hold
that API's toy IDs.

## Tables

```mermaid
erDiagram
  users ||--o{ orders : places
  orders ||--|{ order_items : contains
  users ||--o{ cart_items : has
  users ||--o{ wishlist_items : has

  users {
    uuid id PK
    varchar username UK
    varchar email UK
    varchar password_hash
    varchar role "user or admin"
    text avatar_url
    text address
    boolean is_active
    timestamptz created_at
    timestamptz updated_at
  }
  orders {
    uuid id PK
    uuid user_id FK
    varchar status
    varchar payment_status
    numeric total_amount
    text shipping_address
    boolean cancellation_requested
    text cancellation_reason
    boolean cancellation_approved "null until an admin answers"
    text cancellation_response
    timestamptz created_at
    timestamptz updated_at
  }
  order_items {
    uuid id PK
    uuid order_id FK
    int toy_id
    varchar toy_name
    text toy_image_url
    numeric price_at_purchase
    int quantity
  }
  cart_items {
    uuid id PK
    uuid user_id FK
    int toy_id
    varchar toy_name_cache
    text toy_image_cache
    numeric price_cache
    int quantity
    timestamptz updated_at
  }
  wishlist_items {
    uuid id PK
    uuid user_id FK
    int toy_id
    timestamptz created_at
  }
```

Every foreign key is `ON DELETE CASCADE`.

| Table | Migration | Constraints and indexes |
|---|---|---|
| `users` | `000001_create_users` | `username` and `email` unique; `role` is `user` or `admin`; indexes on `email` and `username`. Enables the `uuid-ossp` extension for `uuid_generate_v4()`. |
| `orders` | `000002_create_orders`, `000005_add_cancellation_columns` | `status` is one of `pending`, `processing`, `shipped`, `delivered` or `cancelled`. `payment_status` is one of `pending`, `paid`, `failed` or `refunded`. Indexes on `user_id` and `created_at DESC`. Migration 5 adds the four `cancellation_*` columns. |
| `order_items` | `000002_create_orders` | `quantity > 0`; index on `order_id`. |
| `cart_items` | `000003_create_cart` | `UNIQUE (user_id, toy_id)`; `quantity > 0`; index on `user_id`. Adding a toy that is already in the cart adds to its quantity (`ON CONFLICT … DO UPDATE` in `cart_repo.go`). |
| `wishlist_items` | `000004_create_wishlist` | `UNIQUE (user_id, toy_id)`; index on `user_id`. |

## Snapshots

`cart_items` copies the toy's name, image URL and price when the toy is added
(`*_cache` columns). `order_items` copies them again at checkout
(`toy_name`, `toy_image_url`, `price_at_purchase`). An order therefore keeps
the price that was charged even if the external catalogue changes later, or
drops the toy.

## Order lifecycle

```mermaid
stateDiagram-v2
  [*] --> processing: checkout (payment_status = paid)
  processing --> shipped: admin PUT /api/admin/orders/:id
  shipped --> delivered: admin
  processing --> cancelled: admin approves a cancellation request
  pending --> cancelled: admin approves a cancellation request
```

The diagram shows the usual path. `PUT /api/admin/orders/:id` can set any of
the five statuses, from any status. Checkout always creates the order as
`processing` / `paid`. Nothing in the code creates a `pending` order.

A user can ask to cancel an order only while it is `pending` or `processing`,
and only once (`RequestCancellation` in `order_service.go`). The admin's answer
sets `cancellation_approved`. Approving also sets `status = 'cancelled'`.
`payment_status` stays `paid`, because there is no refund step.

## Seed data

Migration `000006_seed_data` inserts demo data for local runs:

- one `admin` account and one `user` account. The demo sign-ins are in the
  migration's header comment.
- five orders for the user: three `delivered`, one `shipped` and one
  `processing`. The `processing` order has a pending cancellation request.
- a few cart and wishlist rows.

The addresses in the seed are public street names in Belgrade, not real
customers. [`database/seed.sql`](../database/seed.sql) holds the same
data without the `ON CONFLICT` guards, so it fails if the migration already
ran. Nothing loads it automatically.
