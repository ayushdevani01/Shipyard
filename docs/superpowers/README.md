# Shipyard Superpowers Docs

Index for design specs, implementation plans, research, and local-dev reference for the Shipyard project.

---

## Specs

| Document | Description |
|----------|-------------|
| [Shipyard MVP Design](specs/2026-07-26-shipyard-design.md) | MVP scope — one demo loop, FakeMicroVM locally, minimal surface area. |
| [Shipyard Full-Product Design (V1)](specs/2026-07-26-shipyard-full-design.md) | Full V1 product intent from `spec.md`; every user-visible capability. |

---

## Plans

| Document | Description |
|----------|-------------|
| [Shipyard MVP Implementation Plan](plans/2026-07-26-shipyard-implementation.md) | Step-by-step MVP build: chat → OpenCode → logs + preview. |
| [Shipyard Full-Product Implementation Plan](plans/2026-07-26-shipyard-full-implementation.md) | Full V1 implementation with file map, tasks, and verifier agents. |

---

## Research

| Document | Description |
|----------|-------------|
| [Shipyard Freshness Audit (2026-07-26)](research/2026-07-26-freshness-audit.md) | Primary-source verification of technical claims before implementation. |

---

## Reference

| Document | Description |
|----------|-------------|
| [Feature Matrix](feature-matrix.md) | Capability coverage across MVP vs full product. |
| [Ports](ports.md) | Local port map and service bindings. |
| [Smoke Tests](smoke.md) | End-to-end smoke check procedure and expectations. |
| [E2E Checklist](e2e-checklist.md) | Operator checklist tying env, Make, smoke, and ports. |

---

## Local ports

**Reminder:** API **8088**, gRPC **50051**, hooks **9100**, dashboard **3100**, preview **3000**.

---

## Makefile targets

| Target | Purpose |
|--------|---------|
| `make up` | Start the local stack (Docker Compose). |
| `make down` | Stop and remove local stack containers. |
| `make smoke` | Run end-to-end smoke checks. |
| `make test` | Run Go tests (`go test ./...`). |
| `make build` | Build `shipyard-api` and `shipyard-daemon` binaries. |
