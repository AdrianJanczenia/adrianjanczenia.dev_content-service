# Content service

This Go service supplies Polish and English portfolio content over gRPC, handles CV token requests from RabbitMQ, and streams CV files over HTTP. Redis holds the short-lived CAPTCHA and token state shared with the CAPTCHA service.

## Interfaces

| Interface | Purpose |
| --- | --- |
| gRPC `ContentService.Handle` | Read localized content from `content/pl.json` or `content/en.json`. |
| RabbitMQ CV request queue | Validate the language, solved CAPTCHA state, and CV code; reply with a short-lived download token or an error slug. |
| `GET /download/cv?token=...&lang=...` | Redeem a token and stream the configured PDF. |
| Private HTTP `/internal/cv-codes` | Create, list, deactivate, and audit CV codes for `admin-service`. |

The gRPC contract is in `api/proto/v1/content.proto`. File paths, server ports, token lifetime, and RabbitMQ topology are configured in `config/<environment>/config.yml`. The localized documents use schema v2. Both language files are loaded into memory at startup; startup checks their structure and Polish/English parity before serving content. Restart the service after editing them.

HTTP and RabbitMQ error replies carry distinct, machine-readable slugs for invalid input, unsupported language, CAPTCHA state, and CV failures. The front end translates these slugs from `ui.errors` in the paired Polish and English content files.

## CV authorization

The token process delegates request validation, HMAC code lookup, token generation, CAPTCHA admission, and database reservation to focused tasks. The token is 32 characters generated with `crypto/rand`. A Redis Lua script checks the solved CAPTCHA, decrements attempts for an unknown code without extending the challenge TTL, and atomically records a successful issue. The original CAPTCHA state is removed after issue. A result mapping lets a successful retry for the same CAPTCHA ID and language receive the same still-valid token; a different language is rejected. PostgreSQL locks the code row, checks its administrative flag, expiry, and available limit, and reserves one slot. A unique CAPTCHA ID prevents duplicate reservations. An issued Redis token cannot download a PDF unless its database reservation committed.

The download process opens and checks the selected regular file before redeeming the token; these steps have separate tasks. PostgreSQL checks the token digest, language, expiry, and code state under a row lock, changes the grant to `redeemed`, and increments the download count in one transaction. A token can be redeemed only once, so an interrupted transfer cannot be resumed with that token. The count means an authorized transfer started; it does not prove that the browser received or saved the entire PDF. A background sweep releases expired pending slots. PDF responses are `inline` and carry `Cache-Control: no-store` and `Referrer-Policy: no-referrer`.

`RunGrantExpiry` runs every 15 seconds. It finds pending download grants whose 60-second deadline has passed, locks each affected code, marks those grants `expired`, subtracts them from `reserved_count`, and records expiry events in the same transaction. A request using a code also clears that code's expired grants before checking its limit. The sweep keeps an abandoned reservation from making a limited code appear `used` indefinitely when nobody requests that code again. It does not delete grant history or change a code's own `expiresAt` deadline.

The RabbitMQ worker uses manual acknowledgements and a prefetch of one message per consumer. It publishes replies in confirm mode. If publishing a reply fails, it logs the failure and acknowledges the original request; a client can retry the same CAPTCHA ID while the result mapping is valid. Publisher confirms do not guarantee that a client received the reply.

## CV code API

The admin service calls these routes on the private Compose network. Every request needs `Authorization: Bearer <CONTENT_ADMIN_API_TOKEN>`. Create and deactivate also need `X-Admin-Actor` with the authenticated administrator's UUID. The admin service checks the user's session and role before calling content-service. Never expose the service token to a browser.

| Method and path | Result |
| --- | --- |
| `POST /internal/cv-codes` | `201`; create a custom or generated code. |
| `GET /internal/cv-codes?limit=50&offset=0&status=all` | `200`; list metadata without plaintext codes. |
| `GET /internal/cv-codes/{id}/events?limit=50&offset=0` | `200`; list newest events first, with `data.total` for numbering. |
| `POST /internal/cv-codes/{id}/deactivate` | `200`; deactivate a code. Repeating the request leaves it inactive. |

Create accepts `code` (optional), `note` (up to 1000 Unicode characters), `maxDownloads` (1–1,000,000 or `null` for unlimited), and `expiresAt` (future RFC 3339 timestamp or `null`). A custom code is case sensitive and matches `[A-Za-z0-9_-]{4,64}`. Four-character codes are easy to guess; prefer the automatically generated code or set an expiration and download limit for a short custom code. The response returns metadata as `data.code` and the plaintext code as `data.secret` only once. PostgreSQL stores an HMAC digest, not the plaintext. If a create request times out after reaching the server, check the list before trying again; an automatically generated code may already exist.

List and event responses contain `data.items` and `data.nextOffset`; events also contain `data.total`. `limit` must be 1–100 and `offset` 0–100000. Code metadata contains the ID, note, limit, download and reservation counts, expiry, active flag, and timestamps. The list filter accepts `all`, `active`, `used`, `expired`, and `inactive`. `used` means a limited code has no free slots because downloads and pending reservations reach its limit. This is calculated from the row, not stored as a separate status column.

Responses use `Cache-Control: no-store` and JSON with either `data` or `error: {code, message}`. Error codes are `unauthenticated` (401), `invalid_request` (400), `unsupported_media_type` (415), `code_conflict` (409), `not_found` (404), `method_not_allowed` (405), and `service_unavailable` (503). SQL errors and code values are not returned. Creating or deactivating a code commits the code and its audit event together; deactivation also revokes pending grants.

The Redis issuance script lives in `internal/service/redis/scripts/` and is embedded in the Go binary. It receives all accessed keys explicitly. The adapter uses a single Redis endpoint (`redis.NewClient`); the current multi-key layout is not designed for Redis Cluster hash-slot constraints.

## Configuration

The module requires Go 1.27.3 (see `go.mod`). `APP_ENV=production` selects `config/production/config.yml`; otherwise the local file is used. Supply `REDIS_URL`, `RABBITMQ_URL`, `PGHOST`, `PGDATABASE`, `PGUSER`, `PGPASSWORD`, `CONTENT_ADMIN_API_TOKEN`, and `CV_CODE_HMAC_KEY` through environment variables. All settings also appear in both YAML files; secret fields are empty there. `CV_CODE_HMAC_KEY` is a stable 32-byte Base64 key; changing it makes previously created codes unrecognizable and invalidates pending tokens. Startup validates required settings, migrates the content database, checks Redis with a bounded ping, declares RabbitMQ topology, and starts the HTTP, gRPC, and RabbitMQ consumers. Codes are created through the admin panel; startup no longer imports a password.

CV files belong in `private/` and are selected by language through the configured paths. The directory is excluded from the Docker build context; Compose mounts it at runtime. Do not include real CVs or credentials in tests or documentation.

## Run locally and edit content

1. Start Redis, RabbitMQ, and PostgreSQL. Set `REDIS_URL`, `RABBITMQ_URL`, `PGHOST`, `PGDATABASE`, `PGUSER`, `PGPASSWORD`, `CONTENT_ADMIN_API_TOKEN`, and `CV_CODE_HMAC_KEY` in the environment; the local YAML leaves credentials empty. The CAPTCHA service must use the same Redis instance for CV access to work. The local Compose stack in `adrianjanczenia.dev_tools` provides these dependencies and test credentials.
2. Run `go run .` from this repository root. With `config/local/config.yml`, gRPC listens on port 50051 and HTTP on port 8081. The service also consumes CV token requests from RabbitMQ.
3. For actual CV downloads outside the container, set `cv.files.pl` and `cv.files.en` in your **local configuration** to paths for local PDF files. The supplied paths point under `/app/private/`, as expected in a container. Keep CV files and private configuration out of the repository.

To change page text, edit the corresponding field in `content/pl.json` or `content/en.json`. Keep object keys, page IDs, the `order` arrays of IDs, and the schema version aligned between languages. Lists of descriptive text or technologies may have different lengths. Run `go test ./internal/process/get_content` to check the documents and restart the service to load the new text. The `Dockerfile` copies the content files into the image, but not the private PDFs; mount the latter at runtime.

## Verification

```sh
go test -race ./...
```

Opt-in integration tests use real Redis, RabbitMQ, and an isolated PostgreSQL schema to check token transitions, concurrent issuance, limits, expiry, deactivation, and request/reply delivery:

```sh
go test -race -tags=integration ./internal/service/redis ./internal/service/rabbitmq ./internal/service/postgres
```

Set `REDIS_TEST_URL`, `RABBIT_TEST_URL`, and `POSTGRES_TEST_URL` to local test services. Tests whose variables are unset skip. The PostgreSQL tests create and drop their own temporary schema; use a test database account with schema creation permission.
