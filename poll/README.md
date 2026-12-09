# Poll Microservice

The **Poll Microservice** (`github.com/mzaschel/go-micro/poll`) manages the full lifecycle of polls (create, read, update, delete), enforces result visibility rules, and aggregates voting results fetched from the Vote Microservice.

---

## Package & File Structure

```text
poll/
├── main.go                    # Entrypoint, env loading, MongoDB setup, HTTP server & graceful shutdown
├── Dockerfile                 # Multi-stage Go 1.27 -> Alpine 3.23 container image (default PORT=5081)
├── go.mod / go.sum            # Go module definition (mongo-driver/v2, google/uuid)
├── model/
│   └── poll.go                # Poll, Option, Results, OptionResult types, validation & result aggregation
├── repository/
│   └── repository.go          # MongoDB persistence (PollDB.polls), unique indexes, CRUD operations
├── client/
│   └── vote_client.go         # HTTP client for calling Vote Service's internal endpoint
├── db/
│   └── mongo.go               # MongoDB v2 connection and startup Ping helper
└── handler/
    ├── handler.go             # HTTP routes, JSON encoding/decoding, auth middleware, visibility logic
    ├── cors.go                # Configurable CORS middleware (WithCORS)
    └── handler_test.go        # Unit tests for visibility, CRUD, auth, and error handling
```

---

## Responsibilities & Core Logic

### 1. Poll Creation & Validation (`model/poll.go`, `repository/repository.go`)
When a poll is created (`POST /polls`):
* Request bodies are capped at **1 MiB** (`http.MaxBytesReader`).
* `Poll.Validate()` enforces:
  * Non-empty `title` and `question` (trimmed).
  * At least **2 options**.
  * Every option has a non-empty `label` and a **unique** integer `id`.
* The repository always generates server-side metadata (overwriting any client-supplied values):
  * `_id`: MongoDB `bson.ObjectID`
  * `poll_uuid`: UUID v4 (owner/admin capability token)
  * `vote_key`: UUID v4 (public viewing & voting token)
  * `created_at` & `updated_at`: UTC timestamps

### 2. Result Visibility & Identifier Stripping (`handler/handler.go`)
`GET /polls/{key}` accepts either `poll_uuid` (owner) or `vote_key` (public voter):
* **Owner detection**: `isOwner := (key == poll.PollUUID)`.
* **When results are included**: If `isOwner || poll.ShowResultsBeforeClosed || poll.IsClosed(now)`, the handler fetches all anonymized ballots from the Vote service (`VoteClient.GetVotes`) and attaches both:
  * `votes`: raw `[][]int` array of selected option IDs per ballot (uses `json:"votes,omitzero"` so an empty non-nil slice `[]` is rendered when a poll has 0 votes).
  * `results`: aggregated `Results` object computed by `model.Aggregate(poll, votes)`.
* **Privacy**: If `!isOwner`, `id`, `poll_uuid`, and `vote_key` are zeroed out and omitted from JSON (`omitzero`) so public responses never leak administrative identifiers.

### 3. Result Aggregation (`model/poll.go`)
`model.Aggregate(poll, votes)`:
* Counts total ballots (`total_votes = len(votes)`).
* Counts selections per option ID, ignoring option IDs that no longer exist on the poll (e.g. after an edit) and counting each option at most once per ballot.
* Computes each option's `percentage` relative to `total_votes`, rounded to 1 decimal place (with `allow_multiple: true`, percentages may sum to more than 100%).

### 4. Internal Communication (`client/vote_client.go`)
* `VoteClient` uses an `http.Client` with a **10-second timeout** and propagates request `context.Context`.
* Calls `GET <INTERNAL_URL>/internal/votes/<vote_key>` with `INTERNAL_SECRET_HEADER: <INTERNAL_SECRET>` and `Accept: application/json`.
* If the Vote service fails or returns a non-200 status, `GET /polls/{key}` responds with `502 Bad Gateway`.

### 5. CORS Middleware (`handler/cors.go`)
* `handler.WithCORS(next, allowedOrigins)` wraps the `http.ServeMux`.
* Parses `ALLOWED_CORS_ORIGINS` as a comma-separated list of origins (or `*` to allow all origins).
* Sets `Access-Control-Allow-Origin`, `Access-Control-Allow-Methods` (`GET, POST, PUT, DELETE, OPTIONS`), `Access-Control-Allow-Headers` (`Content-Type, Accept`), `Access-Control-Max-Age` (`86400`), and `Vary: Origin` (for explicit origins).
* Handles `OPTIONS` preflight requests with `204 No Content`.

---

## Data Model & MongoDB Storage

* **Database**: `PollDB`
* **Collection**: `polls`
* **Indexes** (created automatically on startup via `EnsureIndexes`):
  * `poll_uuid` (unique)
  * `vote_key` (unique)

### Document Schema (`model.Poll`)
```json
{
  "id": "65f1a2b3c4d5e6f7a8b9c0d1",
  "poll_uuid": "a1b2c3d4-...",
  "vote_key": "e5f6a7b8-...",
  "title": "Tech Stack Survey",
  "question": "What is your favorite programming language?",
  "description": "Select one or more options.",
  "options": [
    { "id": 1, "label": "Go" },
    { "id": 2, "label": "Rust" }
  ],
  "show_results_before_closed": true,
  "allow_multiple": true,
  "open_until": "2026-12-31T23:59:59Z",
  "updated_at": "2026-12-09T12:00:00Z",
  "created_at": "2026-12-09T12:00:00Z"
}
```

---

## HTTP API Reference

### `POST /polls`
Create a new poll.
* **Request Body**: `title`, `question`, `description`, `options`, `show_results_before_closed`, `allow_multiple`, `open_until` (optional/nullable RFC3339 timestamp).
* **Responses**:
  * `201 Created`: Full `Poll` JSON including generated `id`, `poll_uuid`, `vote_key`, and timestamps.
  * `400 Bad Request`: Invalid JSON or validation failure.
  * `413 Request Entity Too Large`: Body exceeds 1 MiB.

### `GET /polls/{key}`
Retrieve a poll by `vote_key` (public) or `poll_uuid` (owner).
* **Responses**:
  * `200 OK`: Poll JSON, optionally including `votes` and `results`. Identifiers (`id`, `poll_uuid`, `vote_key`) are included only when `{key}` matches `poll_uuid`.
  * `404 Not Found`: No poll matches `{key}`.
  * `502 Bad Gateway`: Failed to retrieve votes from the Vote service.

### `PUT /polls/{poll_uuid}`
Update an existing poll's editable fields (`title`, `question`, `description`, `options`, `show_results_before_closed`, `allow_multiple`, `open_until`). Automatically refreshes `updated_at`.
* **Responses**:
  * `200 OK`: Updated `Poll` JSON.
  * `400 Bad Request`: Invalid JSON or validation failure.
  * `404 Not Found`: Poll not found (providing a `vote_key` also returns `404`).

### `DELETE /polls/{poll_uuid}`
Delete a poll.
* **Responses**:
  * `204 No Content`: Poll deleted.
  * `404 Not Found`: Poll not found (providing a `vote_key` also returns `404`).

### `GET /internal/polls/{vote_key}`
Internal endpoint used by the Vote service to validate polls before accepting/modifying/deleting votes.
* **Headers**: `<INTERNAL_SECRET_HEADER>: <INTERNAL_SECRET>`
* **Responses**:
  * `200 OK`: Full `Poll` JSON.
  * `401 Unauthorized`: Missing or invalid internal secret.
  * `404 Not Found`: No poll matches `{vote_key}` (does not accept `poll_uuid`).

---

## Environment Variables

| Variable | Required | Description | Example |
| :--- | :--- | :--- | :--- |
| `PORT` | Yes | Port to listen on (set to `5081` in Dockerfile) | `5081` |
| `MONGO_URI` | Yes | MongoDB connection string | `mongodb://mongo-poll:27017` |
| `INTERNAL_SECRET` | Yes | Shared secret for `/internal/*` endpoints | `super-secret-token` |
| `INTERNAL_SECRET_HEADER` | Yes | HTTP header name carrying the secret | `X-Internal-Secret` |
| `INTERNAL_URL` | Yes | Base URL of the Vote service (no `/internal/votes` suffix) | `http://vote-service:5080` |
| `ALLOWED_CORS_ORIGINS` | No | Comma-separated allowed browser origins, or `*` | `http://localhost:3000` |

---

## Building, Testing & Running

```bash
# Run unit tests
cd poll
go test ./...

# Build binary
go build .

# Build Docker image
docker build -t mzaschel/poll:1.0.0 .
```
