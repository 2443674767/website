# Chat and Content PostgreSQL Implementation Plan

> For agentic workers: use the repository's Superpowers execution workflow.

**Goal:** Publish the existing chat at /chat/ and move content and chat persistence to PostgreSQL on the production host.

**Architecture:** Nginx fronts separate website, content and chat processes. Content and chat use separate PostgreSQL databases. Chat object authorization remains in Go and objects remain in MinIO.

**Tech Stack:** Go, Vue/Vite, PostgreSQL, MongoDB migration, MinIO, Nginx, Docker Compose.

**Spec:** docs/superpowers/specs/2026-12-02-chat-content-postgresql-design.md

## Global constraints

Preserve existing website routes and links, chat authentication rules including blank passwords, content API contracts, historical IDs and attachment references. Release tags derive from version. Preserve unrelated worktree changes.

## Tasks

- [x] Content: extract the server blog routes and admin handlers into a separate process. Implement PostgreSQL persistence, MongoDB import with retry safety, and validate IDs, pending reviews and interaction deduplication.
- [x] Chat data: implement PostgreSQL for existing metadata and account/social interfaces, and migrate MongoDB metadata and supported legacy SQLite through the existing import semantics. Verify login, sequence continuation, file authorization and private messages.
- [x] Chat web: support /chat/ through Vite and reverse-proxy prefix, including API, WebSocket, media, share links and Cookie paths. Keep standalone development. Verify with browser tests.
- [x] Deployment: provision service roles and the private chat bucket. Add website entry, version-tagged service/image builds, Nginx routing and canary checks. Rehearse migration and verify counts and references before production activation.
- [x] Production: identify authoritative chat history, back up live site and chat, migrate and verify data, then activate on the cloud server and test website links, content, chat and external WebRTC.

## Review focus

Old link paths, legacy chat accounts, overlapping migration runs, continuation of indexed counters, production source identity and safe rollback around writes.
