# Explore Service (gRPC, Go)

Implements the exercise defined in the provided proto while focusing on simplicity, performance and scalability.

- Language: Go 1.22
- RPC: gRPC + protocol buffers
- Storage: SQLite (via `modernc.org/sqlite`) — single binary, no external deps
- Container: Multi-stage Dockerfile
- Pagination: keyset (opaque cursor) for large-scale performance
- Overwrites: `PutDecision` upserts decisions (actor → recipient)
- Mutual likes: computed with an indexed self-join
- Tests: store + gRPC service tests

> Note: the original proto does not include a `go_package` option. I added a non-breaking `option go_package` to enable Go code generation. The service and message schemas are unmodified.

# Running the code with Docker
The project includes a Dockerfile and a docker-compose.yml file
- Run "docker compose up --build" to run the project. The service is available on port: 50051

If docker compose is not available, run:
docker build -t muzz-explore:local .
docker run --rm -p 50051:50051 muzz-explore:local

# Build & Run (local)

# Generate code and run tests
make test

# Run the server (in-memory DB)
make run
# Server listens on :50051

# API summary

- `PutDecision(actor_user_id, recipient_user_id, liked_recipient)` -> upsert decision and return `mutual_likes`
- `CountLikedYou(recipient_user_id)` -> count of incoming likes
- `ListLikedYou(recipient_user_id, pagination_token?)` -> list likers (newest first)
- `ListNewLikedYou(recipient_user_id, pagination_token?)` -> likers excluding those the recipient has liked back

# Example payloads

# PutDecision
{
"actor_user_id": "alice",
"recipient_user_id": "bob",
"liked_recipient": true
}
Response
{
"mutual_likes": false
}

# CountLikedYou
{
"recipient_user_id": "bob"
}
Response
{
"count": 5
}

# ListLikedYou
{
"recipient_user_id": "bob"
}
Response
{
"likers": [
{
"actor_id": "alice",
"unix_timestamp": 1725720000
},
{
"actor_id": "charlie",
"unix_timestamp": 1725720100
}
],
"next_pagination_token": "eyJsYXN0X3RzIjoxNzI1NzIwMDAwLCJsYXN0X2FjdG9yIjoiY2hhcmxpZSJ9"
}

You can pass that next_pagination_token back in the request to fetch the next page:
{
"recipient_user_id": "bob",
"pagination_token": "eyJsYXN0X3RzIjoxNzI1NzIwMDAwLCJsYXN0X2FjdG9yIjoiY2hhcmxpZSJ9"
}

# ListNewLikedYou
{
"recipient_user_id": "bob"
}
Response
{
"likers": [
{
"actor_id": "dave",
"unix_timestamp": 1725720200
}
]
}

# Pagination tokens

Opaque base64 url-safe JSON of the last item on the previous page: `{"last_ts": <unix>, "last_actor": "<id>"}`. This enables keyset pagination (no `OFFSET`) for high scalability.

# Data model

Single `decisions` table:

| column        | type    | notes                                  |
|---------------|---------|----------------------------------------|
| actor_id      | TEXT    | PK(actor_id, recipient_id)             |
| recipient_id  | TEXT    | PK(actor_id, recipient_id)             |
| liked         | INTEGER | 0/1                                    |
| unix_ts       | INTEGER | seconds since epoch; update on upsert  |

Indexes:
- `(recipient_id, liked, unix_ts DESC, actor_id)` — fast list/count for a recipient
- `(recipient_id, actor_id, liked)` — fast reciprocal like checks

## Scaling notes

- Hot partitions/users with hundreds of thousands of decisions are handled efficiently via keyset pagination and covering indexes.
- For production at very large scale, swap SQLite for MySQL/PostgreSQL or DynamoDB:
    - Rows keyed by `(recipient_id, unix_ts DESC, actor_id)` for inbox-style queries.
    - GSI/secondary index on `(actor_id, recipient_id)` for upserts and mutual checks.
- The logic in `internal/store` is abstracted so another implementation can be used.

## Tests

- `internal/store/sqlite_test.go` — covers overwrite, counts, mutual likes, and "new liked you".
- `server_test.go` — spins up an in-memory (bufconn) gRPC server and exercises the happy path.

## Example client snippet

conn, _ := grpc.Dial("localhost:50051", grpc.WithInsecure())
defer conn.Close()
c := explore.NewExploreServiceClient(conn)
_, _ = c.PutDecision(ctx, &explore.PutDecisionRequest{ActorUserId: "a", RecipientUserId: "b", LikedRecipient: true})
cnt, _ := c.CountLikedYou(ctx, &explore.CountLikedYouRequest{RecipientUserId: "b"})
fmt.Println("likes:", cnt.GetCount())


## Assumptions

- Timestamps are server-side `time.Now().Unix()`; the proto already returns `unix_timestamp` for list responses.
- Users are identified by arbitrary strings; no foreign-key checks in this implementation.
- Idempotency: subsequent identical `PutDecision` calls simply update `unix_ts` and keep `liked` value as provided.
