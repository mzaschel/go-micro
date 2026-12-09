# Vote Microservice

The **Vote Microservice** (`github.com/mzaschel/go-micro/vote`) handles casting, inspecting, updating, and deleting votes against active polls, and exposes an internal anonymized feed of ballots to the Poll Microservice.

---

## File Structure

```text
vote/
├── vote.go          # Entrypoint, env validation, MongoDB v2 connect/ping/indexes, graceful shutdown
├── server.go        # VoteServer HTTP routes, JSON helpers, error mapping, auth & CORS middleware
├── logic.go         # Business logic, VoteStore & PollFetcher interfaces, option & poll validation
├── db.go            # VoteRepository (MongoDB persistence for votes.votes & index management)
├── pollClient.go    # PollClient HTTP client for calling Poll Service's internal endpoint
├── models.go        # VoteModel, PollModel, Option, CreateVoteRequest, UpdateVoteRequest
├── Dockerfile       # Multi-stage Go 1.27 -> Alpine 3.20 container image (default PORT=5080)
└── go.mod / go.sum  # Go module definition (mongo-driver/v2, google/uuid)
```

---

## Responsibilities & Core Logic

### 1. Application-Generated Vote Receipts (`logic.go`)
* When a user casts a vote (`POST /votes`), `Logic.NewVote` generates a cryptographically random UUID v4 (`uuid.NewString()`) as `vote_uuid`.
* This `vote_uuid` acts as the voter's private capability token for `GET`, `PUT`, and `DELETE` operations without requiring user accounts.

### 2. Vote Validation Rules (`logic.go`)
Before creating (`NewVote`) or updating (`ChangeVote`) a vote, the service fetches the target poll from the Poll service and validates:
1. **Poll exists**: If the Poll service returns `404`, responds with `ErrPollNotFound` (`404 Not Found`).
2. **Poll is open**: Checks `poll.OpenUntil == nil || !poll.OpenUntil.Before(time.Now())`. Closed polls return `ErrPollClosed` (`403 Forbidden`).
3. **Option selection rules** (`validateOptionIDs`):
   * At least one option must be selected.
   * Multiple options are rejected unless `poll.AllowMultiple` is `true`.
   * Every submitted option ID must exist in `poll.Options`.
   * Duplicate option IDs in the same ballot (e.g., `[1, 1]`) are rejected.

Before deleting (`RemoveVote`), the service verifies the vote exists and that its parent poll is still open.

### 3. Anonymized Internal Feed (`logic.go`, `server.go`)
* `GET /internal/votes/{voteKey}` calls `Logic.GetAllVoteOptions`, which maps all matching `VoteModel` documents to `[][]int` (only each ballot's `option_ids`).
* `vote_uuid` and MongoDB `id` are never returned by this endpoint.
* If a poll has zero votes, an empty JSON array `[]` is returned with `200 OK`.

### 4. Interfaces & Dependency Decoupling (`logic.go`)
`Logic` depends on two small interfaces rather than concrete implementations, enabling straightforward unit testing:
* `VoteStore`: `Create`, `FindByUUID`, `FindByVoteKey`, `UpdateOptionsByUUID`, `DeleteByUUID` (implemented by `*VoteRepository`).
* `PollFetcher`: `GetPollInternal` (implemented by `*PollClient`).

### 5. Internal Communication (`pollClient.go`)
* `PollClient` uses an `http.Client` with a **10-second timeout** and propagates request `context.Context`.
* Builds the endpoint with `url.JoinPath(internalURL, voteKey)` and sends `INTERNAL_SECRET_HEADER: <INTERNAL_SECRET>` and `Accept: application/json`.
* Maps `404` responses to `ErrPollNotFound` and transport/non-2xx/decode errors to `ErrUpstream` (`502 Bad Gateway`).

### 6. HTTP Hardening & CORS (`server.go`)
* `decodeJSON[T]` enforces a **1 MiB** body limit (`http.MaxBytesReader`), rejects unknown JSON fields (`DisallowUnknownFields`), and rejects trailing data after the first JSON object.
* `http.Server` configures `ReadHeaderTimeout` (5s), `ReadTimeout` (10s), `WriteTimeout` (10s), and `IdleTimeout` (60s), with graceful shutdown on `SIGINT`/`SIGTERM`.
* `withCORS` wraps the `http.ServeMux` using `ALLOWED_CORS_ORIGINS` (comma-separated origins or `*`) and handles `OPTIONS` preflight requests with `204 No Content`.

---

## Data Model & MongoDB Storage

* **Database**: `votes`
* **Collection**: `votes`
* **Indexes** (created automatically on startup via `EnsureIndexes`):
  * `vote_uuid` (unique)
  * `vote_key` (non-unique, for fast aggregation queries)

### Document Schema (`VoteModel`)
```json
{
  "id": "65f1a2b3c4d5e6f7a8b9c0d2",
  "vote_uuid": "9f8e7d6c-...",
  "vote_key": "e5f6a7b8-...",
  "option_ids": [1, 2]
}
```

### Request DTOs (`models.go`)
* `CreateVoteRequest`: `{"vote_key": "string", "option_ids": [1, 2]}`
* `UpdateVoteRequest`: `{"option_ids": [1, 4]}`

Using separate DTOs ensures clients cannot inject or overwrite `id`, `vote_uuid`, or `vote_key` on updates.

---

## HTTP API Reference

### `POST /votes`
Cast a new vote for an open poll.
* **Request Body**: `CreateVoteRequest` (`vote_key`, `option_ids`)
* **Responses**:
  * `201 Created`: Full `VoteModel` JSON including generated `vote_uuid`.
  * `400 Bad Request`: Invalid JSON, missing `vote_key`, or invalid/duplicate `option_ids`.
  * `403 Forbidden`: Target poll is closed.
  * `404 Not Found`: Target poll does not exist.
  * `502 Bad Gateway`: Poll service unreachable or returned an unexpected error.

### `PUT /votes/{voteUuid}`
Update the selected `option_ids` of an existing vote while its poll is still open.
* **Request Body**: `UpdateVoteRequest` (`option_ids`)
* **Responses**:
  * `200 OK`: Updated `VoteModel` JSON.
  * `400 Bad Request`: Invalid JSON or invalid `option_ids`.
  * `403 Forbidden`: Parent poll is closed.
  * `404 Not Found`: Vote or parent poll not found.
  * `502 Bad Gateway`: Poll service unavailable.

### `GET /votes/{voteUuid}`
Retrieve a previously cast vote by its receipt UUID.
* **Responses**:
  * `200 OK`: Full `VoteModel` JSON.
  * `404 Not Found`: Vote not found.

### `DELETE /votes/{voteUuid}`
Withdraw a vote while its parent poll is still open.
* **Responses**:
  * `204 No Content`: Vote deleted.
  * `403 Forbidden`: Parent poll is closed.
  * `404 Not Found`: Vote or parent poll not found.
  * `502 Bad Gateway`: Poll service unavailable.

### `GET /internal/votes/{voteKey}`
Internal endpoint used by the Poll service to collect ballots for result aggregation.
* **Headers**: `<INTERNAL_SECRET_HEADER>: <INTERNAL_SECRET>`
* **Responses**:
  * `200 OK`: JSON array of option ID arrays (e.g., `[[1, 2], [2], [1, 3]]` or `[]` if no votes exist).
  * `401 Unauthorized`: Missing or invalid internal secret.

---

## Environment Variables

| Variable | Required | Description | Example |
| :--- | :--- | :--- | :--- |
| `PORT` | Yes | Port to listen on (accepts `5080` or `:5080`; `5080` in Dockerfile) | `5080` |
| `MONGO_URL` | Yes | MongoDB connection string | `mongodb://mongo-vote:27017` |
| `INTERNAL_SECRET` | Yes | Shared secret for `/internal/*` endpoints | `super-secret-token` |
| `INTERNAL_SECRET_HEADER` | Yes | HTTP header name carrying the secret | `X-Internal-Secret` |
| `INTERNAL_URL` | Yes | Internal Poll service URL prefix (must include `/internal/polls`) | `http://poll-service:5081/internal/polls` |
| `ALLOWED_CORS_ORIGINS` | No | Comma-separated allowed browser origins, or `*` | `http://localhost:3000` |

---

## Building & Running

```bash
# Build binary (always build the package, not a single file)
cd vote
go build .

# Run locally
go run .

# Build Docker image
docker build -t mzaschel/vote:1.0.0 .
```
