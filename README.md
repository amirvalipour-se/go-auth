# goauth

A from-scratch authentication system built in Go to understand how real-world auth works.

> This is an educational project. Every design decision is explained so you can learn, not just copy.

---

## Table of Contents

- [Why Build This?](#why-build-this)
- [How Authentication Actually Works](#how-authentication-actually-works)
- [Architecture Overview](#architecture-overview)
- [The Layers Explained](#the-layers-explained)
- [Domain Logic (No Database)](#domain-logic-no-database)
- [Middleware: The Gatekeeper](#middleware-the-gatekeeper)
- [Session Management](#session-management)
- [The Full Request Lifecycle](#the-full-request-lifecycle)
- [Quick Start](#quick-start)
- [API Reference](#api-reference)
- [Environment Variables](#environment-variables)
- [Project Structure](#project-structure)

---

## Why Build This?

Most developers use auth libraries (Firebase, Auth0, NextAuth) without understanding what happens underneath. This project builds every piece from scratch:

1. **Password hashing** — Why bcrypt, not SHA256?
2. **JWT tokens** — What's inside a token? Why two tokens (access + refresh)?
3. **Session management** — What's a session? Why store it in Redis?
4. **Middleware** — How does the server know who you are on every request?

After going through this codebase, you'll understand how services like Google, GitHub, and Twitter handle your login.

---

## How Authentication Actually Works

Here's what happens when you log into any modern app:

```
1. You enter phone + password
2. Server looks up your account
3. Server verifies the password hash
4. Server creates a "session" (a record that you're logged in)
5. Server gives you a "token" (a digital pass you show on every request)
6. On every future request, you show the token → server checks the session → grants access
```

### Why Not Just Send the Password Every Time?

Sending your password with every request is dangerous:
- If someone intercepts one request, they have your password forever
- You can't "log out" — the password is still valid
- You can't limit session scope (e.g., "log out all devices")

Instead, we issue **tokens** that:
- Expire after a time limit
- Can be revoked (logged out)
- Are scoped to a specific device/session

### Access Token vs Refresh Token

| | Access Token | Refresh Token |
|---|---|---|
| **Lifetime** | 15 minutes | 30 days |
| **Purpose** | Access protected resources | Get a new access token |
| **Stored** | Client memory (not disk) | Client storage (secure) |
| **Revoked?** | No (just expires) | Yes (on logout) |

**Why two tokens?** Short-lived access tokens limit damage if stolen. The refresh token lets you get new access tokens without re-entering your password.

---

## Architecture Overview

```
                    ┌─────────────────────────────┐
                    │         HTTP Client          │
                    │    (curl, browser, app)      │
                    └──────────────┬──────────────┘
                                   │
                    ┌──────────────▼──────────────┐
                    │       Router (Chi)           │
                    │   Which handler handles /me? │
                    └──────────────┬──────────────┘
                                   │
                    ┌──────────────▼──────────────┐
                    │      Middleware              │
                    │  ┌────────────────────────┐  │
                    │  │ 1. Extract Bearer token│  │
                    │  │ 2. Verify JWT          │  │
                    │  │ 3. Find session in Redis│ │
                    │  │ 4. Attach user to ctx  │  │
                    │  └────────────────────────┘  │
                    └──────────────┬──────────────┘
                                   │
                    ┌──────────────▼──────────────┐
                    │       Controller            │
                    │  Parse request, call service│
                    └──────────────┬──────────────┘
                                   │
                    ┌──────────────▼──────────────┐
                    │        Service              │
                    │  Business logic lives here   │
                    └──────┬──────────────┬───────┘
                           │              │
              ┌────────────▼──┐    ┌──────▼────────────┐
              │   Repository  │    │   Auth Domain      │
              │ (Postgres/    │    │   (Pure logic,     │
              │  Redis)       │    │    no database)    │
              └───────────────┘    └───────────────────┘
```

This is called **Clean Architecture** (or Onion Architecture). The key principle: **inner layers never depend on outer layers**.

- `domain/auth/` has zero imports from repository, service, or controller
- `service/` only knows about repository interfaces, not PostgreSQL or Redis
- `controller/` only knows about services, not database details

This makes the code testable, swappable, and understandable.

---

## The Layers Explained

### 1. Domain Layer — Pure Logic

The domain layer contains **business rules with zero dependencies**. No database, no HTTP, no framework.

```
internal/domain/
├── auth/
│   ├── jwt.go        → Generate and verify JWT tokens
│   ├── password.go   → Hash and verify passwords
│   └── refresh.go    → Generate and hash refresh tokens
├── user/
│   └── user.go       → User entity (data structure)
└── session/
    └── session.go    → Session entity (data structure)
```

**Why is this important?** You can test `auth.HashPassword("test")` without starting a database. You can swap Redis for PostgreSQL without changing business logic.

### 2. Repository Layer — Data Access

Repositories know **how** to store and retrieve data, but not **why**.

```go
// This is the interface (what service layer sees)
type SessionRepository interface {
    Save(ctx, session) error
    Find(ctx, id, uid) (*Session, error)
    Revoke(ctx, uid, id) error
    // ...
}

// This is the implementation (Redis-specific)
type RedisSessionRepo struct {
    rds *redis.Client
}
```

**Why use interfaces?** Tomorrow you might want to move sessions from Redis to PostgreSQL. You implement a new `PostgresSessionRepo` — service code doesn't change at all.

### 3. Service Layer — Business Logic

Services orchestrate domain logic and repositories.

```go
func (s *SessionService) Create(ctx, userID, ip, userAgent) (*TokenPair, error) {
    // 1. Generate session ID (domain logic)
    sid := uuid.New().String()

    // 2. Generate refresh token (domain logic)
    refreshToken, _ := auth.GenerateRefreshToken()

    // 3. Hash the refresh token before storing (domain logic)
    sess := Session{
        RefreshTokenHash: auth.HashRefreshToken(refreshToken),
        // ...
    }

    // 4. Save session to Redis (repository)
    s.sessionRepo.Save(ctx, sess)

    // 5. Generate access token (domain logic)
    accessToken, _ := s.jwt.GenerateAccessToken(sid, userID)

    return &TokenPair{AccessToken, refreshToken}, nil
}
```

### 4. Controller Layer — HTTP Handling

Controllers parse HTTP requests and return HTTP responses. They contain **zero business logic**.

```go
func (c *UserController) Login(w http.ResponseWriter, r *http.Request) {
    // Parse request
    var req loginRequest
    json.NewDecoder(r.Body).Decode(&req)

    // Call service (business logic)
    user, err := c.user.Login(r.Context(), req.Phone, req.Password)
    tokens, err := c.session.Create(r.Context(), user.ID, ...)

    // Return response
    jsonResponse(w, loginResponse{user, tokens}, http.StatusOK)
}
```

### 5. Middleware — Cross-Cutting Concerns

Middleware runs **before** handlers. Auth middleware:

```
Request → Extract Bearer token → Verify JWT → Find session → Attach to context → Handler
```

```go
// Inside middleware
ctx = context.WithValue(r.Context(), UserIDKey, claims.UID)
ctx = context.WithValue(ctx, SIDKey, claims.SID)
next.ServeHTTP(w, r.WithContext(ctx))

// Inside handler
uid := middleware.GetUserID(r.Context())  // Works!
```

---

## Domain Logic (No Database)

### Password Hashing (`internal/domain/auth/password.go`)

```go
hash, _ := auth.HashPassword("mypassword")
// → "$2a$10$N9qo8uLOickgx2ZMRZoMye..." (bcrypt hash)

auth.VerifyPassword(hash, "mypassword")  // → true
auth.VerifyPassword(hash, "wrong")       // → false
```

**Why bcrypt, not SHA256?**
- SHA256 is fast — attackers can try billions of passwords per second
- bcrypt is deliberately slow (100ms per hash) — makes brute-force impractical
- bcrypt includes a "salt" — same password produces different hashes

### JWT Tokens (`internal/domain/auth/jwt.go`)

JWT = JSON Web Token. It's a signed piece of data:

```
eyJhbGciOiJIUzI1NiJ9.eyJzaWQiOiIxMjM0NSIsInVpZCI6IjY3ODkwIn0.signature
  └── Header ──────────┘ └──────── Payload ────────────────┘ └─ Sign ─┘
```

**What's in the payload?**
```json
{
  "sid": "session-uuid",     // Which session this token belongs to
  "uid": "user-uuid",        // Which user owns this session
  "exp": 1783969472,         // Expires at (Unix timestamp)
  "iat": 1783968572          // Issued at (Unix timestamp)
}
```

**Why sign it?** So clients can't forge tokens. Only the server knows the secret.

### Refresh Tokens (`internal/domain/auth/refresh.go`)

Refresh tokens are **long-lived** credentials stored in Redis (hashed).

```go
token, _ := auth.GenerateRefreshToken()
// → "uuid.random-bytes-hex"

hashed := auth.HashRefreshToken(token)
// → SHA256 hash (what we store in Redis)
```

**Why hash refresh tokens?** If Redis is compromised, attackers get hashes, not valid tokens.

---

## Middleware: The Gatekeeper

Every authenticated request passes through this flow:

```
┌─────────────────────────────────────────────────┐
│ 1. Read "Authorization: Bearer <token>" header  │
│    ↓                                             │
│ 2. Verify JWT signature + expiration            │
│    ↓                                             │
│ 3. Extract SID (session ID) from token          │
│    ↓                                             │
│ 4. Look up session in Redis                     │
│    ↓                                             │
│ 5. Check if session is revoked                  │
│    ↓                                             │
│ 6. Attach userID + sessionID to request context │
│    ↓                                             │
│ 7. Pass to handler                              │
└─────────────────────────────────────────────────┘
```

If any step fails → return 401 Unauthorized.

---

## Session Management

A **session** is a record of a logged-in state. Each device/browser gets its own session.

```
Redis Key:   session:{user_id}:{session_id}
Value:       { id, user_id, refresh_token_hash, ip, user_agent, created_at, expires_at, revoked_at }
TTL:         24 hours
```

**Why store sessions in Redis?**
- Fast reads (microseconds)
- Built-in TTL (auto-expire)
- Easy to revoke (delete or mark as revoked)

### Session Lifecycle

```
Login → Create session → Return tokens
                          ↓
Every request → Verify JWT → Check session exists → Check not revoked
                          ↓
Refresh → Verify refresh token → Rotate tokens → Update session
                          ↓
Logout → Mark session as revoked → Future requests fail
                          ↓
Logout All → Mark ALL user sessions as revoked
```

---

## The Full Request Lifecycle

Here's what happens step-by-step when you call `GET /me`:

```
1. Client sends:
   GET /me
   Authorization: Bearer eyJhbGciOi...

2. Chi router matches /me → routes to auth middleware

3. Middleware:
   a. Extracts token from header
   b. Verifies JWT signature (HS256 with JWT_SECRET)
   c. Decodes payload → gets SID + UID
   d. Calls sessionRepo.Find(SID, UID) → queries Redis
   e. Checks session.RevokedAt is nil
   f. Sets context values: uid, sid

4. Handler (GetMe):
   a. Gets uid from context: middleware.GetUserID(ctx)
   b. Calls userService.GetByID(ctx, uid) → queries PostgreSQL
   c. Returns user as JSON

5. Response:
   HTTP 200
   { "id": "...", "name": "Amir", "phone": "0912..." }
```

---

## Quick Start

### Prerequisites
- Go 1.22+
- Docker & Docker Compose

### 1. Start databases

```bash
docker compose up -d
```

This starts:
- PostgreSQL on port 5432
- Redis on port 6379

### 2. Configure

```bash
cp .env.sample .env
# Edit .env if needed (defaults work with docker-compose)
```

### 3. Run the server

```bash
go run cmd/api/main.go
```

Server starts on `http://localhost:3000`.

### 4. Try it

```bash
# Register
curl -X POST http://localhost:3000/register \
  -H "Content-Type: application/json" \
  -d '{"name":"Amir","phone":"09121234567","password":"secret"}'

# Login (returns tokens)
curl -X POST http://localhost:3000/login \
  -H "Content-Type: application/json" \
  -d '{"phone":"09121234567","password":"secret"}'

# Use the access_token from login
TOKEN="paste-access-token-here"

# Get your profile
curl http://localhost:3000/me -H "Authorization: Bearer $TOKEN"

# See all your sessions
curl http://localhost:3000/sessions -H "Authorization: Bearer $TOKEN"

# Logout
curl -X POST http://localhost:3000/logout -H "Authorization: Bearer $TOKEN"
```

---

## API Reference

### POST /register
Create a new account.

**Request:**
```json
{ "name": "Amir", "phone": "09121234567", "password": "secret" }
```

**Response (201):**
```json
{ "id": "uuid", "name": "Amir", "phone": "09121234567", "created_at": "..." }
```

### POST /login
Authenticate and get tokens.

**Request:**
```json
{ "phone": "09121234567", "password": "secret" }
```

**Response (200):**
```json
{
  "user": { "id": "...", "name": "Amir", "phone": "..." },
  "tokens": {
    "access_token": "eyJhbGci...",
    "refresh_token": "uuid.hex-bytes"
  }
}
```

### GET /me
Get current user profile. Requires: `Authorization: Bearer <access_token>`

**Response (200):**
```json
{ "id": "...", "name": "Amir", "phone": "09121234567", "created_at": "..." }
```

### POST /refresh
Get new access token using refresh token. Requires: `Authorization: Bearer <access_token>`

**Request:**
```json
{ "refresh_token": "uuid.hex-bytes" }
```

**Response (200):**
```json
{ "access_token": "new...", "refresh_token": "new..." }
```

### POST /logout
Revoke current session. Requires: `Authorization: Bearer <access_token>`

**Response (200):**
```json
{ "message": "logged out" }
```

### POST /logout-all
Revoke all sessions for current user. Requires: `Authorization: Bearer <access_token>`

**Response (200):**
```json
{ "message": "all sessions revoked" }
```

### GET /sessions
List all active sessions. Requires: `Authorization: Bearer <access_token>`

**Response (200):**
```json
[
  {
    "id": "session-uuid",
    "device": "",
    "ip": "[::1]:63734",
    "user_agent": "curl/8.7.1",
    "created_at": "...",
    "expires_at": "..."
  }
]
```

### DELETE /sessions/{id}
Delete a specific session. Requires: `Authorization: Bearer <access_token>`

**Response (200):**
```json
{ "message": "session deleted" }
```

---

## Environment Variables

| Variable | Default | Description |
|----------|---------|-------------|
| `DB_HOST` | localhost | PostgreSQL host |
| `DB_PORT` | 5432 | PostgreSQL port |
| `DB_USER` | postgres | PostgreSQL user |
| `DB_PASSWORD` | postgres | PostgreSQL password |
| `DB_NAME` | identity_service | Database name |
| `REDIS_ADDR` | localhost:6379 | Redis address |
| `REDIS_PASSWORD` | (empty) | Redis password |
| `JWT_SECRET` | change-me | Secret for signing JWTs |
| `ACCESS_TOKEN_TTL` | 15m | Access token lifetime |
| `REFRESH_TOKEN_TTL` | 720h | Refresh token lifetime (30 days) |

---

## Project Structure

```
goauth/
├── cmd/api/main.go                  Entry point — wires everything together
├── config/config.go                 Loads .env into typed config struct
├── internal/
│   ├── domain/                      Pure business logic (no database imports)
│   │   ├── auth/
│   │   │   ├── jwt.go              JWT generation and verification
│   │   │   ├── password.go         bcrypt hash and verify
│   │   │   └── refresh.go          Refresh token generation and hashing
│   │   ├── user/
│   │   │   └── user.go             User entity
│   │   └── session/
│   │       └── session.go          Session entity
│   ├── middleware/
│   │   └── auth.go                 Authentication middleware
│   ├── repository/
│   │   ├── repository.go           Interfaces (contracts)
│   │   ├── user/user.go            PostgreSQL implementation
│   │   └── session/session.go      Redis implementation
│   ├── service/
│   │   ├── user.go                 User business logic
│   │   └── session.go              Session business logic
│   └── controller/
│       ├── user.go                 User HTTP handlers
│       └── session.go              Session HTTP handlers
├── adapter/
│   ├── postgres/db.go              GORM connection setup
│   └── redis/cache.go              Redis client setup
├── docker-compose.yml              PostgreSQL + Redis
├── .env.sample                     Environment template
└── README.md                       This file
```

---

## Key Takeaways

1. **Domain logic has no dependencies** — test `auth.HashPassword()` without a database
2. **Interfaces enable swappability** — change Redis to PostgreSQL without touching service code
3. **Middleware handles cross-cutting concerns** — auth logic lives in one place
4. **Two tokens = security** — short-lived access + long-lived refresh
5. **Hash everything sensitive** — passwords (bcrypt), refresh tokens (SHA256)
6. **Sessions are revocable** — unlike JWTs alone, you can invalidate a session instantly
