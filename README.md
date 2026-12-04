# Magic API

## Prerequisites

- Go 1.25+
- PostgreSQL 12+
- Docker and Docker Compose (for local development)
- Make
- [swag](https://github.com/swaggo/swag) CLI (for Swagger generation)

## Getting Started

### 1. configure

```bash
cp .env.example .env
cp -n cmd/_storeinit/config.yaml config/config.yaml
# Set POSTGRES_PASSWORD and generate MAGIC_CUSTOMER_SECRET with openssl rand -base64 48
```

### 2. Start local infrastructure

```bash
make local        # starts PostgreSQL via Docker Compose
```

### 3. Build and run

```bash
make              # builds magic + storeinit binaries
make run          # loads .env and starts the server
```

The API is available at `http://localhost:5002`.

### 4. Database migrations

Migrations run automatically at startup via `storeinit`. To run manually:

```bash
./bin/storeinit --up
```

## API Endpoints

Swagger UI: `http://localhost:5002/swagger/index.html`

## Development

### Genkit (assistant catalogue)

The optional AI assistant uses Genkit Go and Gemini. Set the following variables
in the API environment, then restart the API:

```dotenv
GEMINI_API_KEY=your-server-side-key
MAGIC_AI_MODEL=googleai/gemini-flash-latest
```

Without a key, the API starts normally and the assistant is disabled. The admin
page `/assistant` checks `GET /api/admin/ai/status` and sends product details to
`POST /api/admin/ai/product-draft`. Both endpoints require administrator access.
Drafts are editable and are never saved or published automatically. Do not send
customer information to the assistant. Keep the provider key out of the admin
configuration and Git.

In the product creation/edit form, the catalogue assistant can also analyze the
primary photo after upload. The admin calls `POST /api/admin/ai/product-photo`
with a product image key and the existing editorial fields. New uploads accept
JPEG and PNG only. The API reads catalogue images from the configured R2 bucket
(JPEG, PNG, or WebP already stored, up to 5 MiB),
then returns structured suggestions for empty fields. The administrator chooses
which suggestions to apply; the normal product save remains a separate action.
Prices, SKU, stock, sizes and publication status are not generated from images.

### Run tests

```bash
make test
```

### Regenerate Swagger docs

```bash
swag init --dir ./cmd/magic,. --parseDependency --parseInternal --parseDepth 1 --output docs --outputTypes yaml,go
```

### Adding an OAuth provider

1. Add the provider in `auth/auth.go` → `Init()`
2. No route changes needed — the `/:provider` pattern handles it automatically

### Docker

```bash
# Local dev stack
make local

# Production image
docker build -t magic-api:latest .
docker run --env-file .env -p 5002:5002 magic-api:latest
```

