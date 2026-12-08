# Simple Poll Service

A lightweight, anonymous-first polling system built with **Go**. This service provides a public RESTful API that allows users to create, manage, and analyze polls, as well as cast and modify votes without requiring user accounts or authentication.

Instead of traditional login credentials, ownership and modification rights are secured via cryptographically unique UUIDs and poll-specific vote keys.

---

## Architecture Overview

The system is decoupled into two independent microservices to separate poll lifecycle management from high-throughput vote ingestion:

```text
+-------------------+       +-------------------+
|   Poll Service    | <---> |   Vote Service    |
+-------------------+       +-------------------+
         |                           |
         v                           v
  [ Polls Storage ]           [ Votes Storage ]
```

1. **Poll Microservice**: Handles the lifecycle of a poll (creation, updates, retrieval, and result aggregation/analysis).
2. **Vote Microservice**: Handles casting and updating votes against active polls.

---

## Core Features & Security Model

### Zero-Authentication Design
* **Frictionless Participation**: Users do not need to register or log in to create a poll or cast a vote.
* **True Anonymity**: No personal identifiable information (PII), IP tracking, or session cookies are required to participate.

### Capability-Based Access Control (UUIDs & Keys)
* **Poll Management (`poll_uuid` / `admin_token`)**: Creating a poll returns a unique UUID required to edit or close the poll later.
* **Vote Casting (`vote_key`)**: Each poll generates a unique `vote_key` (or public poll ID) that participants use to submit their ballots.
* **Vote Modification (`vote_uuid`)**: Upon casting a vote, the user receives a unique `vote_uuid`. Presenting this UUID allows the user to change their selected option at any time while the poll remains open.

---

## Microservices Breakdown

### 1. Poll Microservice
Responsible for managing poll definitions and presenting aggregated analytics.

* **Create Polls**: Define a question, a list of selectable options, and optional expiration settings. Returns a public `vote_key` for sharing and a private `poll_uuid` for administration.
* **Edit Polls**: Update poll titles, descriptions, or options using the unique `poll_uuid`.
* **Analyze Results**: Retrieve real-time vote counts, percentages, and participation metrics by aggregating data from the Vote Microservice.

#### Endpoints
| Method | Endpoint | Description | Access Requirement | Request Body | Response Body |
| :--- | :--- | :--- | :--- | :--- | :--- |
| `POST` | `/polls` | Create a new poll | Public | Full DB-Object except ids and timestamps, open_until is optional | Full DB-Object including ids |
| `GET` | `/polls/{vote_key/poll_uuid}` | View poll details & options, returns the results when criteria applies | Public (`vote_key`) or Private (`poll_uuid`) | - | Full DB object excluding ids (`id`, `poll_uuid`, `vote_key`) if not called with the `poll_uuid`. If criteria matches, the raw ballots are attached as `"votes": [[1, 2, 3], [1, 2], [2, 3]]` and the aggregated analysis as `"results"` (see below). The `vote_uuid` will never be shown. |
| `PUT` | `/polls/{poll_uuid}` | Edit an existing poll | Private (`poll_uuid`) | Full DB-Object except ids and timestamps, open_until is optional | Full DB-Object including ids |
| `DELETE` | `/polls/{poll_uuid}` | Delete a poll | Private (`poll_uuid`) | - | - (`204 No Content`) |
| `GET` | `/internal/polls/{vote_key}` | Get the details for a poll with the provided vote key (the `poll_uuid` is not accepted here) | Internal (`internal_secret`) | - | Full DB-Object |

Unknown keys return `404 Not Found`. Invalid poll definitions return `400 Bad Request`: `title` and `question` must not be empty, at least two options are required, option ids must be unique and labels must not be empty.

##### Results object

```json
{
    "total_votes": 4, // number of ballots (participants)
    "options": [
        { "id": 1, "label": "Go", "count": 3, "percentage": 75.0 },
        { "id": 2, "label": "Rust", "count": 2, "percentage": 50.0 }
    ]
}
```

`percentage` is the share of ballots that selected the option, rounded to one decimal. With `allow_multiple=true` the percentages can add up to more than 100.

##### Editing a poll that already has votes

Options and `allow_multiple` can still be changed after votes were cast. Existing ballots are not modified: option ids that no longer exist are ignored in `results` (they remain in the raw `votes`).

##### Result display criteria

Results are returned from `GET /polls/{vote_key/poll_uuid}` if the listed criteria applies

* **Owner**: Can always see the results. Therefore, the endpoint should be called with the `poll_uuid`.
* **Voter**: Can see the results when the poll is closed.
* **Result displaying enabled**: If the owner chose `show_results_before_closed=true`, results are always visible.

#### Database Object

```json
{
    "id": "string", // internal id from MongoDB (stored as _id)
    "poll_uuid": "string", // unique id to edit the poll
    "title": "string",
    "question": "string",
    "description": "string",
    "vote_key": "string", // unique id which grants view and voting access
    "options": [ // array with available options, each with an id and a label
        {
            "id": 1,
            "label": "string"
        }
    ],
    "show_results_before_closed": true, // if true, results are shown before the poll is closed
    "allow_multiple": true, // if true, users can select multiple options
    "open_until": "date", // date, when the poll closes. Can either be set on creation for a fixed date or updated to set closed immediately. If null, the poll never expires.
    "updated_at": "date",
    "created_at": "date"
}
```

---

### 2. Vote Microservice
Responsible for validating incoming ballots and maintaining vote state.

* **Cast a Vote**: Submit a choice for a specific poll using its `vote_key`. Returns a unique `vote_uuid` receipt.
* **Edit a Vote**: Change a previously cast vote to a different option using the issued `vote_uuid`.
* **Vote Validation**: Ensures the target poll exists, is active, and that the selected option ID is valid.

#### Endpoints
| Method | Endpoint | Description | Access Requirement | Request Body | Response Body |
| :--- | :--- | :--- | :--- | :--- | :--- |
| `POST` | `/votes` | Cast a new vote (`vote_key` + `option_id`) | Public (`vote_key`) | `vote_key` and `option_ids` | Full DB-Object |
| `PUT` | `/votes/{vote_uuid}` | Update an existing vote | Private (`vote_uuid`) | `option_ids` | Full DB-Object |
| `GET` | `/votes/{vote_uuid}` | Check the status of a specific vote | Private (`vote_uuid`) | - | Full DB-Object |
|`DELETE` | `/votes/{vote_uuid}` | Delete a vote | Private (`vote_uuid`) | - | - |
| `GET` | `/internal/votes/{vote_key}` | Get the votes for a poll with the provided `vote_key` | Internal (`internal_secret`) | - | Array of `option_ids` |

#### Database Object

```json
{
    "_id": 1, // internal id from MongoDB
    "vote_uuid": "string", // unique uuid to edit this vote
    "vote_key": "string", // refers to the poll
    "option_ids": [1, 2, 3] // the id(s) of the selected options
}
```

---

## Tech Stack

* **Language**: Go (Golang) 1.27+
* **Communication**: REST over HTTP/JSON
* **Identifiers**: UUID v4 (`github.com/google/uuid`)
* **Containerization**: Docker & Docker Compose *(Recommended for local orchestration)*
* **Database**: MongoDB

---

## Getting Started

### Prerequisites
* [Go 1.27+](https://go.dev/dl/) installed on your machine
* Docker & Docker Compose (optional, for running both services together)

### Configuration

Both services are configured via environment variables. All variables are required.

| Variable | Poll Service | Vote Service |
| :--- | :--- | :--- |
| MongoDB connection | `MONGO_URI` | `MONGO_URL` |
| `INTERNAL_SECRET` | Shared secret for the internal endpoints (same value in both services) | same |
| `INTERNAL_SECRET_HEADER` | Name of the header carrying the secret, e.g. `X-Internal-Secret` (same value in both services) | same |
| `INTERNAL_URL` | Base URL of the vote service, e.g. `http://localhost:5080` | Full URL of the poll service's internal endpoint, e.g. `http://localhost:5081/internal/polls` |
| `PORT` | Listen port (Docker image default: `5081`) | Listen port (Docker image default: `5080`) |

### Running Locally

1. **Clone the repository**
   ```bash
   git clone https://github.com/mzaschel/go-micro.git
   cd go-micro
   ```

2. **Start the Poll Microservice**
   ```bash
   cd poll
   go mod download
   MONGO_URI=mongodb://localhost:27017 INTERNAL_SECRET=changeme INTERNAL_SECRET_HEADER=X-Internal-Secret \
     INTERNAL_URL=http://localhost:5080 PORT=5081 go run .
   ```

3. **Start the Vote Microservice** *(in a new terminal)*
   ```bash
   cd vote
   go mod download
   MONGO_URL=mongodb://localhost:27017 INTERNAL_SECRET=changeme INTERNAL_SECRET_HEADER=X-Internal-Secret \
     INTERNAL_URL=http://localhost:5081/internal/polls PORT=5080 go run .
   ```

4. **Run the tests**
   ```bash
   cd poll
   go test ./...
   ```

### Quick Usage Example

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
*Response returns the full poll object including `poll_uuid` (keep secret to edit) and `vote_key` (share with voters).*

**2. Cast a Vote**
```bash
curl -X POST http://localhost:5080/votes \
  -H "Content-Type: application/json" \
  -d '{
    "vote_key": "<POLL_VOTE_KEY>",
    "option_ids": [1, 2]
  }'
```
*Response returns `vote_uuid` (keep secret to change your vote).*

**3. Change Your Vote**
```bash
curl -X PUT http://localhost:5080/votes/<YOUR_VOTE_UUID> \
  -H "Content-Type: application/json" \
  -d '{
    "option_ids": [1, 4]
  }'
```

---

## Contributing and License

This is a university project. No license, no contributing.