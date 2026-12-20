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

### Assistant catalogue

The optional assistant calls any OpenAI-compatible chat API. Provider, model
and key come from configuration. Restart the API after changing them.

```dotenv
MAGIC_AI_API_KEY=your-server-side-key
MAGIC_AI_MODEL=gemini-3.5-flash
MAGIC_AI_BASE_URL=https://api.mammouth.ai/v1
```

`config/magic.yaml` holds the same `ai.model` and `ai.base_url` fields. An
environment variable overrides the file. Point `base_url` at another
`/v1` endpoint (OpenAI, OpenRouter, …) and set `model` to that provider's
model id. No code change is required.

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

Migration `020_ai_usage` creates the usage ledger and AI settings. In the admin,
open Settings → IA to enable/disable generations and change the default shared
daily quota (200 requests, reset at midnight UTC) and per-user rolling minute
quota (5). Both text and photo workflows consume the same quotas. PostgreSQL
serializes admission across replicas; unsuccessful attempts also count. The
`GET /api/admin/ai/usage` endpoint reports daily/monthly request counts and
provider-reported input, output and reasoning tokens. Prompts and images are
not stored in this ledger. Missing token metrics are not estimated; the usage
view is not an invoice or a monetary spending limit.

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


### Business Analyst dans Magic Admin

La page **Analyse commerciale** s’ouvre sur une synthèse déterministe des 7, 30 ou 90 dernières journées terminées à Tunis. La route administrateur `GET /api/admin/stats/sales-brief?days=7` compare deux périodes consécutives de même durée dans une transaction PostgreSQL en lecture seule. La synthèse détaille les effets du volume de commandes et du panier moyen, les plus fortes variations de ventes par produit et la référence à examiner en priorité. Son ouverture ne consomme aucun token.

L’onglet **Rapports mensuels** appelle `POST /api/admin/ai/business-analyst` avec une question et un mois terminé au format `YYYY-MM` (fuseau Africa/Tunis). Les questions proposées déclenchent directement un rapport. Une question libre peut déclencher une classification par le modèle configuré, limitée à un appel et 32 tokens de sortie. Le fournisseur reçoit uniquement la question et la liste des intentions. Chaque rapport est soumis aux quotas IA partagés et à un délai de 12 secondes.

Le total des ventes correspond aux commandes en TND hors annulations, après remise et livraison incluse. Le classement des meilleures ventes utilise les quantités. Le rapport des plus fortes baisses compare les montants des lignes produit entre les deux mois. Les vues sont cumulées depuis le début du suivi. Le rapport de stock utilise le stock disponible au moment de la demande. Les suggestions commerciales sont des hypothèses à tester.

Le journal `ai_usage` enregistre les appels sous `businessAnalyst`. Appliquer la migration 020 avant utilisation. Pour estimer le coût par réponse, renseigner dans la section `ai` de la configuration le modèle tarifé (`pricing_model`) et ses tarifs contractuels en USD par million de tokens (`input_usd_per_million` et `output_usd_per_million`).

Les suites Go et Nuxt existantes exécutent les tests de l’agent. La CI Go fournit `MAGIC_TEST_POSTGRES_DSN` au test `TestPostgresAnalystReports`. Une évaluation facultative des intentions sur le modèle réel utilise quatre questions synthétiques et consomme des tokens. Avec les variables fournisseur `MAGIC_AI_API_KEY`, `MAGIC_AI_MODEL` et `MAGIC_AI_BASE_URL` configurées, lancer `MAGIC_ANALYST_LIVE_EVAL=1 go test ./service -run TestAnalystLiveIntentEvaluation -count=1 -v`.

### Agent Marketing et orchestration

Dans **Atelier marketing**, choisir une fiche active en TND ayant au moins une variante disponible. Une fiche produit et la synthèse des ventes permettent également de transmettre le produit à l’atelier. L’API relit la fiche lors de la préparation. Les formats disponibles sont la publication Instagram et l’e-mail avec objet. La relecture dans Magic Admin autorise la copie et toute modification du texte invalide cette relecture. Le brouillon reste dans la session de la page.

`POST /api/admin/ai/marketing-draft` prend `product_id`, `channel` (`instagram` ou `email`), `angle` (`discovery`, `variants` ou `auto`) et, pour `auto`, un `brief` de 400 caractères maximum. Les angles explicites fonctionnent sans fournisseur. Pour un brief libre, une action privée Genkit choisit une intention parmi les angles autorisés. Le prix, les déclinaisons et le lien sont assemblés en Go à partir du catalogue. Le modèle reçoit le brief éditorial seul en plus de ses instructions.

Les routes admin sélectionnent le workflow. L’orchestrateur Go vérifie le contexte de l’acteur et réserve le quota commun dans PostgreSQL avant toute lecture de la photo, consultation du catalogue marketing ou génération. Il limite les appels modèle à un par exécution. Les plafonds de sortie sont de 32 tokens pour le routage Marketing ou Business Analyst, 2 048 pour la rédaction catalogue et 4 096 pour la photo. Les délais correspondants sont de 12, 22 et 25 secondes. Les lectures statistiques de la synthèse des ventes restent indépendantes du fournisseur. Le suivi dans **Assistant catalogue → Activité des agents** détaille les demandes, les échecs et les tokens mesurés pour chaque workflow.

Pour évaluer le routage Marketing sur le fournisseur configuré avec deux briefs synthétiques, lancer `MAGIC_MARKETING_LIVE_EVAL=1 go test ./service -run '^TestMarketingLiveAngleEvaluation$' -count=1` avec les variables fournisseur du Business Analyst. Les autres tests utilisent des réponses contrôlées et vérifient également le refus des intentions inconnues, le partage du quota et la réinitialisation de la relecture.
