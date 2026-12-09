# Simple Poll Service

A lightweight, anonymous-first polling system built with **Go**, **MongoDB**, and a self-contained **HTML/JS frontend**. Users can create, manage, and analyze polls as well as cast, update, and withdraw votes without accounts or login credentials.

Ownership and modification rights are secured via cryptographically unique UUIDs (`poll_uuid`, `vote_uuid`) and poll-specific public keys (`vote_key`).

---

## Architecture Overview

The system consists of a static HTML frontend and two independent Go microservices, each backed by its own isolated MongoDB instance:

```text
                +-------------------------+
                |  HTML Frontend          |
                |  (index.html)           |
                +-----------+-------------+
                            |
            +---------------+---------------+
            | HTTP/JSON + CORS              | HTTP/JSON + CORS
            v                               v
+-----------------------+       +-----------------------+
|   Poll Service (:5081)| <---> |   Vote Service (:5080)|
+-----------+-----------+       +-----------+-----------+
            |  Internal HTTP (secret header)|
            v                               v
   [ mongo-poll / PollDB ]       [ mongo-vote / votes ]
```

1. **Poll Microservice (`poll/`)**: Manages poll lifecycles (creation, updates, deletion), enforces result visibility rules, and aggregates vote results. See [poll/README.md](poll/README.md) for the full breakdown.
2. **Vote Microservice (`vote/`)**: Validates incoming ballots against active polls, maintains vote state, and serves anonymized option arrays to the Poll service. See [vote/README.md](vote/README.md) for the full breakdown.
3. **Web Frontend (`index.html`)**: Single-file, dependency-free web UI for creating polls, voting, editing/deleting votes, viewing live results, and sharing direct links.

---

## Implemented Features

### Security & Access Control
* **Zero-Authentication Participation**: No user accounts, PII, IP tracking, or session cookies.
* **Capability-Based Access**:
  * `poll_uuid` (private): Grants owner access to edit, close, delete, and always view results for a poll.
  * `vote_key` (public): Grants participants access to view a poll and cast votes. Public `GET /polls/{vote_key}` responses strip internal identifiers (`id`, `poll_uuid`, `vote_key`).
  * `vote_uuid` (private receipt): Application-generated UUID v4 returned when casting a vote; allows viewing, updating, or deleting that vote while the poll is open.
* **Internal Service-to-Service Auth**: Internal endpoints (`/internal/polls/{vote_key}` and `/internal/votes/{vote_key}`) require a shared secret header verified with constant-time comparison (`crypto/subtle`).
* **Configurable CORS**: Both services wrap their `http.ServeMux` with CORS middleware driven by the `ALLOWED_CORS_ORIGINS` environment variable (supports comma-separated origins or `*`, plus `OPTIONS` preflight handling).

### Poll & Vote Capabilities
* **Single & Multiple Choice**: Configurable per poll via `allow_multiple`.
* **Optional Expiration**: Polls can specify an `open_until` timestamp (or `null` to stay open indefinitely) and can be closed immediately by updating `open_until`.
* **Strict Validation**:
  * Poll creation/updates require a title, question, and at least 2 options with unique IDs and non-empty labels.
  * Vote creation/updates verify the poll exists, is currently open, respects `allow_multiple`, contains valid option IDs from the poll, and has no duplicate option IDs.
* **Result Visibility & Aggregation**:
  * Results are attached to `GET /polls/{key}` when requested by the **owner** (`poll_uuid`), when the poll is **closed**, or when `show_results_before_closed` is `true`.
  * Returns both raw anonymized ballots (`votes`: `[[1, 2], [1]]`, never exposing `vote_uuid`) and pre-aggregated counts/percentages (`results`).
* **Operational Hardening**: Startup MongoDB ping & index creation, request body size limits (1 MiB), HTTP server/client timeouts, context propagation, and graceful shutdown on `SIGINT`/`SIGTERM`.

---

## Microservices Summary

### Poll Service (`poll/`)
Detailed documentation: **[poll/README.md](poll/README.md)**

| Method | Endpoint | Access | Request Body | Response |
| :--- | :--- | :--- | :--- | :--- |
| `POST` | `/polls` | Public | Poll fields (`title`, `question`, `description`, `options`, `allow_multiple`, `show_results_before_closed`, optional `open_until`) | `201 Created` — Full poll object including `id`, `poll_uuid`, `vote_key` |
| `GET` | `/polls/{key}` | Public (`vote_key`) or Owner (`poll_uuid`) | — | `200 OK` — Poll object (IDs omitted for non-owners) plus `votes` & `results` when visibility criteria match |
| `PUT` | `/polls/{poll_uuid}` | Owner (`poll_uuid`) | Editable poll fields | `200 OK` — Updated poll object |
| `DELETE` | `/polls/{poll_uuid}` | Owner (`poll_uuid`) | — | `204 No Content` |
| `GET` | `/internal/polls/{vote_key}` | Internal (`INTERNAL_SECRET_HEADER`) | — | `200 OK` — Full poll object |

### Vote Service (`vote/`)
Detailed documentation: **[vote/README.md](vote/README.md)**

| Method | Endpoint | Access | Request Body | Response |
| :--- | :--- | :--- | :--- | :--- |
| `POST` | `/votes` | Public (`vote_key`) | `{"vote_key": "...", "option_ids": [1, 2]}` | `201 Created` — Full vote object including `vote_uuid` |
| `PUT` | `/votes/{vote_uuid}` | Private (`vote_uuid`) | `{"option_ids": [1, 4]}` | `200 OK` — Updated vote object |
| `GET` | `/votes/{vote_uuid}` | Private (`vote_uuid`) | — | `200 OK` — Full vote object |
| `DELETE` | `/votes/{vote_uuid}` | Private (`vote_uuid`) | — | `204 No Content` |
| `GET` | `/internal/votes/{vote_key}` | Internal (`INTERNAL_SECRET_HEADER`) | — | `200 OK` — Array of `option_ids` (`[[1, 2], [2]]`), never exposing `vote_uuid` |

---

## HTML Frontend (`index.html`)

[index.html](index.html) is a single, self-contained HTML/CSS/JavaScript web interface with no build step or external dependencies.

### Configuration
Open `index.html` and adjust the three constants at the top of the `<script>` block to match your deployment:

```js
const POLL_API_URL = "http://localhost:5081";
const VOTE_API_URL = "http://localhost:5080";
const FRONTEND_URL = "http://localhost:3000/index.html";
```

Make sure the origin where `index.html` is hosted (e.g. `http://localhost:3000`) is included in `ALLOWED_CORS_ORIGINS` for both backend services.

### Frontend Features & Shareable URLs
* **Vote & Results Tab**: Open a poll, cast single- or multi-choice ballots, view live bar-chart results, and look up/update/delete an existing vote.
* **Create Poll Tab**: Build polls with dynamic options, toggle `allow_multiple` and `show_results_before_closed`, set an optional `open_until` deadline, and view recently created polls saved in `localStorage`.
* **Manage Poll Tab**: Load a poll by `poll_uuid`, edit fields/options, close the poll immediately, delete it, and inspect owner-only results.
* **Direct Shareable Links** (`createShareableUrl`):
  * `?key=<vote_key>` — Opens the poll directly in the **Vote & Results** tab.
  * `?admin=<poll_uuid>` — Opens the poll directly in the **Manage Poll** tab.
  * `?vote=<vote_uuid>` — Loads the voter's saved ballot so they can review, update, or delete it.

---

## Running with Docker Compose

[docker-compose.yml](docker-compose.yml) runs four containers on an isolated `backend-network` bridge:
* `poll-service` (`mzaschel/poll:1.0.0`, exposed on host port `5081`)
* `vote-service` (`mzaschel/vote:1.0.0`, exposed on host port `5080`)
* `mongo-poll` (`mongo:latest`, internal only, volume `mongo-poll_data`)
* `mongo-vote` (`mongo:latest`, internal only, volume `mongo-vote_data`)

### 1. Create a `.env` file in the project root

```env
# Shared internal authentication between poll-service and vote-service
INTERNAL_SECRET=change-me-to-a-strong-secret
INTERNAL_SECRET_HEADER=X-Internal-Secret

# Comma-separated allowed frontend origins (or * for local testing)
ALLOWED_CORS_ORIGINS=http://localhost:3000

# Poll service configuration
POLL_MONGO_URL=mongodb://mongo-poll:27017
POLL_INTERNAL_URL=http://vote-service:5080

# Vote service configuration
VOTE_MONGO_URL=mongodb://mongo-vote:27017
VOTE_INTERNAL_URL=http://poll-service:5081/internal/polls
```

> **Note on `INTERNAL_URL` format:** `poll-service` appends `/internal/votes/{vote_key}` to `POLL_INTERNAL_URL` (base URL only), whereas `vote-service` appends `/{vote_key}` directly to `VOTE_INTERNAL_URL` (must include `/internal/polls`).

### 2. Start the stack

```bash
docker compose up -d
```

To build the Docker images locally instead of pulling prebuilt images:

```bash
docker build -t mzaschel/poll:1.0.0 ./poll
docker build -t mzaschel/vote:1.0.0 ./vote
docker compose up -d
```

### 3. Serve the frontend

Serve `index.html` using any static file server on the origin configured in `ALLOWED_CORS_ORIGINS` (for example, port `3000`):

```bash
python3 -m http.server 3000
# Open http://localhost:3000/index.html
```

---

## Running Locally (Without Docker)

### Prerequisites
* Go 1.27+ (see `go.mod` in `poll/` and `vote/`)
* Running MongoDB instance(s)

### Start the Poll Service
```bash
cd poll
export PORT=5081
export MONGO_URI="mongodb://localhost:27017"
export INTERNAL_SECRET="dev-secret"
export INTERNAL_SECRET_HEADER="X-Internal-Secret"
export INTERNAL_URL="http://localhost:5080"
export ALLOWED_CORS_ORIGINS="http://localhost:3000"
go run .
```

### Start the Vote Service
```bash
cd vote
export PORT=5080
export MONGO_URL="mongodb://localhost:27017"
export INTERNAL_SECRET="dev-secret"
export INTERNAL_SECRET_HEADER="X-Internal-Secret"
export INTERNAL_URL="http://localhost:5081/internal/polls"
export ALLOWED_CORS_ORIGINS="http://localhost:3000"
go run .
```

---

## Quick Usage Example

**1. Create a Poll**
```bash
curl -X POST http://localhost:5081/polls \
  -H "Content-Type: application/json" \
  -d '{
    "title": "Tech Stack Survey",
    "question": "What is your favorite programming language?",
    "description": "Vote for the languages you enjoy using the most.",
    "options": [
      { "id": 1, "label": "Go" },
      { "id": 2, "label": "Rust" },
      { "id": 3, "label": "Python" },
      { "id": 4, "label": "TypeScript" }
    ],
    "show_results_before_closed": true,
    "allow_multiple": true,
    "open_until": "2026-12-31T23:59:59Z"
  }'
```

**2. Cast a Vote**
```bash
curl -X POST http://localhost:5080/votes \
  -H "Content-Type: application/json" \
  -d '{
    "vote_key": "<POLL_VOTE_KEY>",
    "option_ids": [1, 2]
  }'
```

**3. Change Your Vote**
```bash
curl -X PUT http://localhost:5080/votes/<YOUR_VOTE_UUID> \
  -H "Content-Type: application/json" \
  -d '{
    "option_ids": [1, 4]
  }'
```

---

## Tech Stack

* **Language**: Go (`go 1.27.4`)
* **Database**: MongoDB (`go.mongodb.org/mongo-driver/v2 v2.10.1`)
* **Identifiers**: UUID v4 (`github.com/google/uuid v1.6.0`)
* **Frontend**: Vanilla HTML5, CSS3, ES6 JavaScript (`index.html`)
* **Containerization**: Multi-stage Alpine Dockerfiles + Docker Compose

---

## Contributing and License

This is a university project. No license, no contributing.
