# 🌳 ContextEngine

> **Continuously audit your enterprise knowledge base.** A Go-powered RAG observability pipeline that flags stale docs, duplicate articles, contradictions, and missing cross-references — all using Xiaomi MiMo's reasoning model.

ContextEngine watches your wiki / Notion / Confluence / handbook and produces a daily audit report: which articles are out of date, which conflict with newer guidance, which topics have coverage gaps. Built for ops, technical writing, and DevRel teams that operate at scale.

## Why this consumes 1-12M tokens / day

The audit pipeline runs four independent agents over every active article:

```
                           ┌─────────────────────┐
   article in              │   embed + retrieve  │
   wiki  ──────────────►   │  (top-k neighbours) │
                           └──────────┬──────────┘
                                      │
            ┌─────────────────────────┼──────────────────────────┐
            ▼                         ▼                          ▼
    ┌───────────────┐         ┌───────────────┐         ┌───────────────┐
    │   classify    │         │  contradict   │         │  gap-finder   │
    │   (taxonomy + │         │  (cross-doc   │         │ (orphan refs, │
    │   freshness)  │         │   conflicts)  │         │  missing topic)│
    └───────┬───────┘         └───────┬───────┘         └───────┬───────┘
            │                         │                          │
            └─────────────────────────┼──────────────────────────┘
                                      │
                                      ▼
                           ┌─────────────────────┐
                           │   health-report     │
                           │   (priority-ranked) │
                           └─────────────────────┘
```

| Stage | Tokens / article | Notes |
|---|---|---|
| embed + retrieve | 8K-30K | embedding + neighbour pull |
| classify | 12K-40K | taxonomy fit, freshness, audience |
| contradict | 30K-90K | scans 5-10 neighbours per article |
| gap-finder | 18K-45K | cross-ref completeness, orphan detection |
| health-report | 14K-35K | synthesis + prioritised remediation |
| **total / article** | **80K-240K** | |

## Token economics

| KB scale | Articles | Daily diff | Tokens / day |
|---|---|---|---|
| Small handbook | 50 | 2-5 changes | ~400K |
| Mid-team wiki | 500 | 10-30 changes | ~3M |
| Enterprise wiki + diff audits | 2000+ | 50-200 changes | ~10M |
| Continuous audit + answer-bot | 5000+ | 500+ Q&A | ~12M peak |

## Endpoints

ContextEngine exposes a Gin-based REST + HTMX-friendly server:

- `POST /api/articles` — ingest an article (embed + index)
- `POST /api/articles/audit` — run full 4-stage audit on one article
- `POST /api/articles/diff-audit` — re-audit a list of changed article ids
- `POST /api/ask` — RAG-grounded knowledge query
- `GET /api/usage` — token consumption stats
- `GET /api/usage/timeline` — 7-day timeline JSON
- HTML routes (HTMX-driven): `/`, `/library`, `/audit`, `/ask`, `/usage`

## Quickstart

```bash
# Backend (Go 1.22+)
cd backend
cp .env.example .env  # set MIMO_API_KEY
go mod tidy
go run ./cmd/contextengine
# → server on http://127.0.0.1:7700
```

The frontend is **server-rendered with html/template + HTMX** — no JS build step. Open the server URL and the UI is delivered directly.

## Stack

- **Backend**: Go 1.22, Gin, html/template, OpenAI Go SDK
- **Frontend**: HTMX 1.9 + Bootstrap 5 (CDN), no JS bundler
- **AI**: Xiaomi MiMo v2.5 (reasoning) + MiMo embeddings
- **Storage**: in-memory index (FAISS adapter optional)
- **License**: BSD-3-Clause

## Why Go?

For a continuously running daemon that ingests articles, embeds them, and runs background diff audits, Go's native concurrency (goroutines + channels) is a better fit than Python's async or Node's event loop. ContextEngine spawns one goroutine per article during a batch audit and uses a worker pool to bound MiMo API concurrency.
