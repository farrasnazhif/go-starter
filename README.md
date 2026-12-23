# Go Starter

## Clean Architecture

```mermaid
flowchart LR
    Client[Client]
    Handler[Handler<br/>Delivery]
    Service[Service<br/>Use Case]
    Repository[Repository<br/>Data Access]
    PostgreSQL[(PostgreSQL)]
    Client -->|HTTP| Handler
    Handler -->|DTO| Service
    Service -->|Entity| Repository
    Repository -->|SQL| PostgreSQL
```

## Layer Responsibilities

| Layer          | Responsibility                                     | Depends On             |
| -------------- | -------------------------------------------------- | ---------------------- |
| **Handler**    | Parse HTTP requests, call service, return response | service, dto, response |
| **Service**    | Business logic, validation, orchestration          | repository, entity     |
| **Repository** | Data access only (no business logic)               | database, entity       |
| **Entity**     | Pure domain/business structs                       | nothing                |
| **DTO**        | API request/response shapes                        | nothing                |

## Stack

- **Go 1.27+** — language
- **Chi** — HTTP router
- **PostgreSQL** — database
- **Resend** — transactional email (OTP)
- **Dodo Payments** — subscription billing
- **Swagger** — API documentation
- **golang-jwt** — JWT authentication
- **validator/v10** — request validation

## Features

- OTP-based email verification & registration
- JWT authentication (login, protected routes)
- User profile & billing info
- Dodo Payments subscription (checkout, cancel at period end, webhook)
- Rate limiting per route group
- Swagger/OpenAPI docs at `/api/v1/swagger/` (disabled when `ENV=production`)
- Clean architecture (handler → service → repository → entity)

## Project Structure

```
cmd/
└── api/
    └── main.go                 # Composition root
internal/
├── entity/                     # Domain entities & errors
│   ├── user.go
│   ├── otp.go
│   └── errors.go
├── dto/
│   ├── request/                # Request DTOs
│   │   ├── auth.go
│   │   └── billing.go
│   └── response/               # Response DTOs
│       ├── auth.go
│       ├── user.go
│       └── billing.go
├── repository/                 # Data access (PostgreSQL)
│   ├── user_repository.go
│   ├── otp_repository.go
│   └── billing_repository.go
├── service/                    # Business logic
│   ├── auth_service.go
│   ├── user_service.go
│   └── billing_service.go
├── handler/                    # HTTP handlers
│   ├── auth_handler.go
│   ├── user_handler.go
│   └── billing_handler.go
├── middleware/                 # HTTP middleware
│   ├── auth.go
│   ├── cors.go
│   └── ratelimit.go
├── router/                     # Route definitions
│   └── router.go
├── helpers/                    # Shared utilities
│   ├── json.go
│   ├── context.go
│   └── validator.go
├── database/                   # DB connection
│   └── postgres.go
├── mailer/                     # Email service
│   └── resend.go
└── dodo/                       # Dodo Payments client
    └── client.go
```

## Getting Started

### Prerequisites

- Go 1.27+
- PostgreSQL 16+
- Docker & Docker Compose
- [`migrate`](https://github.com/golang-migrate/migrate) CLI

### Setup

**1. Clone and rename the project**

```bash
git clone https://github.com/farrasnazhif/go-starter.git my-project
cd my-project
```

**2. Replace module name**

Replace `github.com/yourname/my-project` with your actual module path.

```bash
OLD_MODULE="github.com/farrasnazhif/go-starter"
NEW_MODULE="github.com/yourname/my-project"
```

macOS:
```bash
find . -type f -name "*.go" -exec sed -i '' "s|$OLD_MODULE|$NEW_MODULE|g" {} +
sed -i '' "s|$OLD_MODULE|$NEW_MODULE|g" go.mod
```

Linux:
```bash
find . -type f -name "*.go" -exec sed -i "s|$OLD_MODULE|$NEW_MODULE|g" {} +
sed -i "s|$OLD_MODULE|$NEW_MODULE|g" go.mod
```

**3. (Optional) Rename the database**

Edit `POSTGRES_DB` in `docker-compose.yml` to your project name.

**4. Copy environment config**

```bash
cp .envrc.example .envrc
# Edit .envrc with your values
direnv allow .
```

**5. Start PostgreSQL**

```bash
docker compose up -d
```

**6. Run migrations**

```bash
make migrate-up
```

**7. Run the server**

```bash
go run cmd/api/main.go
```

Or with hot reload:
```bash
air
```

API runs on `http://localhost:8080`  
Swagger UI at `http://localhost:8080/api/v1/swagger/`

## Current API Endpoints

| Method | Endpoint                               | Auth | Description           |
| ------ | -------------------------------------- | ---- | --------------------- |
| GET    | `/api/v1/health`                       | —    | Health check          |
| POST   | `/api/v1/auth/register`                | —    | Register user         |
| POST   | `/api/v1/auth/otp/send`                | —    | Send OTP              |
| POST   | `/api/v1/auth/otp/verify`              | —    | Verify OTP & activate |
| POST   | `/api/v1/auth/login`                   | —    | Login                 |
| GET    | `/api/v1/users/me`                     | ✓    | Get profile           |
| GET    | `/api/v1/users/billing`                | ✓    | Get billing info      |
| POST   | `/api/v1/billing/subscriptions`        | ✓    | Create checkout       |
| DELETE | `/api/v1/billing/subscriptions`        | ✓    | Cancel subscription   |
| POST   | `/api/v1/billing/webhook`              | —    | Dodo Payments webhook |
| GET    | `/api/v1/swagger/*`                    | —    | API docs              |

## Dodo Payments Setup

1. In the [dashboard](https://app.dodopayments.com) (test mode), create a subscription product and set `DODO_PAYMENTS_PRO_PRODUCT_ID`. Its subscription period must be longer than its payment frequency, or it expires after one charge.
2. Create an API key and set `DODO_PAYMENTS_API_KEY`.
3. Add a webhook for `https://<your-api>/api/v1/billing/webhook`, select only the `subscription.*` events, and set its secret as `DODO_PAYMENTS_WEBHOOK_KEY`.
4. In production, use live-mode values and `DODO_PAYMENTS_BASE_URL=https://live.dodopayments.com`.

## Make Commands

```bash
make test              # Run tests (set TEST_DB_ADDR to a migrated, disposable DB to include repository tests)
make migration NAME    # Create migration
make migrate-up        # Run migrations
make migrate-down      # Rollback migrations
make gen-docs          # Generate Swagger docs
make seed              # Seed database
```

## Environment Variables

See [`.envrc.example`](.envrc.example) for all available variables.
