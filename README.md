# LinkedIn Clone API

A REST backend for a professional network, written in Go with Gin, GORM and PostgreSQL. It covers accounts and sessions, profiles, connections, posts, and job listings with applications.

[Postman collection](https://www.postman.com/tyo-team/workspace/dot/collection/32354585-29d3bd01-8e84-471c-89a6-c24beaf5743c?action=share&creator=32354585)

## Features

- **Accounts and sessions**: registration, login, email verification and password reset with six-digit codes that expire after 15 minutes. Access tokens are JWTs; refresh tokens are opaque and tied to a stored session. Users can list their sessions and revoke one or all of them, and a password reset revokes them all.
- **Profiles**: view and edit a profile, upload a picture, search users.
- **Connections**: send, accept, reject and remove requests, list mutual connections, block and unblock users. Only the user who placed a block can lift it.
- **Posts**: create, edit and delete posts with an optional image, like them, comment on them.
- **Jobs**: publish, edit, search and filter listings, and apply with a cover letter and a resume (PDF or Word, up to 5 MB). Only the owner of a listing sees its applications.
- **File storage**: images and resumes are stored as private S3 objects and served through time-limited presigned URLs.
- **Operations**: structured JSON logs with request and trace IDs, per-IP rate limiting, readiness checks, graceful shutdown, and a background job that removes expired sessions.

## Architecture

Each feature under `internal/api` has its own handler, service and repository. Services depend on the repository interfaces in `internal/domain`, not on GORM, which is what lets most tests run on in-memory fakes.

```mermaid
flowchart LR
    Client --> MW["Gin middleware<br/>recovery, tracing, rate limit, JWT"]
    MW --> H["Handlers<br/>validation, HTTP status codes"]
    H --> S["Services<br/>business and ownership rules"]
    S --> R["Repository interfaces"]
    R --> DB[("PostgreSQL")]
    S --> Redis[("Redis<br/>one-time codes")]
    S --> S3["AWS S3"]
    S --> SMTP
    W["Session cleanup job"] --> DB
```

```
cmd/app            API server
cmd/migrate        migration command
internal/api       auth, user, post and job modules (dto, handler, service, repository)
internal/domain    entities and repository interfaces
internal/config    configuration, router and dependency wiring
internal/middleware
internal/infrastructure/database   connection and SQL migrations
internal/background                session cleanup
pkg                JWT, logging, S3, Redis, SMTP, response and pagination helpers
test               API tests, integration tests and fakes
```

## Tech stack

Go 1.24, Gin, GORM, PostgreSQL, goose (migrations), Redis, AWS S3, golang-jwt, bcrypt, validator, logrus, testify, GitHub Actions.

## Running locally

You need Go 1.24 or newer, PostgreSQL and Redis. S3 credentials are only needed for uploads, and SMTP credentials only for sending email.

```bash
git clone https://github.com/nandanatyo/linkedin-clone-be.git
cd linkedin-clone-be
cp .env.example .env      # then fill in your database settings
createdb linkedin_clone
go run ./cmd/app
```

The server applies pending migrations at startup and listens on `http://localhost:8080`. `GET /ready` reports whether PostgreSQL and Redis are reachable.

`.env.example` describes every setting. Two matter in production: `JWT_SECRET` must have at least 32 characters, and `TRUSTED_PROXIES` must list your reverse proxy, otherwise all clients behind it share one rate limit.

## Tests

```bash
go test ./...
```

This runs without external services. API tests send requests through the real router, middleware, handlers and services on top of in-memory repositories; unit tests cover JWT handling, configuration and middleware.

The integration tests run the real migrations and SQL against PostgreSQL. They are skipped unless `TEST_DB_NAME` is set:

```bash
createdb linkedin_clone_test
TEST_DB_NAME=linkedin_clone_test TEST_DB_USER=postgres TEST_DB_PASSWORD=... go test ./...
```

`TEST_DB_HOST` (default `localhost`), `TEST_DB_PORT` (`5432`) and `TEST_DB_SSLMODE` (`disable`) are optional. The suite empties every table, so the database name must contain `test`. CI runs both groups with a PostgreSQL service container.

## API overview

All paths are relative to `/api/v1`. "Token" routes need an `Authorization: Bearer <access_token>` header. List endpoints accept `limit` (default 10, maximum 100) and `offset`.

| Area | Method and path | Access |
| --- | --- | --- |
| Auth | `POST /auth/register`, `/auth/login`, `/auth/refresh`, `/auth/forgot-password`, `/auth/reset-password` | Public |
| | `POST /auth/verify-email`, `POST /auth/logout` | Token |
| | `GET /auth/sessions`, `DELETE /auth/sessions`, `DELETE /auth/sessions/:sessionId` | Token |
| Users | `GET /users/:id`, `GET /users/search?q=` | Public |
| | `GET /users/profile`, `PUT /users/profile`, `POST /users/profile/picture` | Token |
| Connections | `GET /users/connections`, `/requests`, `/sent`, `/status/:userId`, `/mutual/:userId` | Token |
| | `POST /users/connections/request`, `/:id/accept`, `/:id/reject`; `DELETE /users/connections/:id` | Token |
| | `POST` and `DELETE /users/connections/block/:userId` | Token |
| Posts | `GET /posts/:id`, `/posts/:id/comments`, `/posts/:id/likes`, `/posts/user/:user_id` | Public |
| | `GET /posts`, `POST /posts`, `PUT /posts/:id`, `DELETE /posts/:id` | Token |
| | `POST` and `DELETE /posts/:id/like`, `POST /posts/:id/comments` | Token |
| | `PUT` and `DELETE /posts/comments/:commentId` | Token |
| Jobs | `GET /jobs`, `GET /jobs/:id`, `GET /jobs/search?q=` (filters: `job_type`, `experience_level`, `location`) | Public |
| | `POST /jobs`, `PUT /jobs/:id`, `DELETE /jobs/:id`, `POST /jobs/:id/apply` | Token |
| | `GET /jobs/:id/applications`, `GET /jobs/my/jobs`, `GET /jobs/my/applications` | Token |

Outside the versioned API: `GET /health`, `GET /ready` and `GET /background` (session cleanup status).

## Known limitations

- Revoking a session stops it from being refreshed, but an access token that was already issued stays valid until it expires (24 hours by default).
- Refresh tokens are not rotated, and are stored unhashed.
- `GET /posts` returns the caller's own posts; it does not yet include posts from connections.
- Applications have a status field, but there is no endpoint for the job owner to change it.
- Rate limits are kept in memory, so each instance counts separately.
