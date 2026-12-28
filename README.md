# ISAC ML Anti-Cheat

A self-contained stack that scores **The Division 2** players for cheating.
Point it at a player and it returns the v8 detector's verdict: an automatic flag
from a single deterministic rule, or a ranking for human review. It makes **no**
automated bans beyond that one auditable rule.

The scoring engine is extracted from a larger Division 2 moderation API,
stripped of all moderation, persistence and merit machinery — just player in,
verdict out.

The whole stack has exactly **one public endpoint**:

```
GET /analyze/{platform}/{username}
```

Everything else runs as an internal service on a private network.

---

## What's in the box

| Service             | Exposure   | Role                                                                              |
| ------------------- | ---------- | --------------------------------------------------------------------------------- |
| **stats-processor** | **public** | The `/analyze` API. Resolves a player via ubi-go, maps the stats and scores them. |
| **isac-ai-sidecar** | internal   | Loads the v8 scikit-learn models and scores (`/predict`).                         |
| **ubi-go**          | internal   | Ubisoft Connect proxy. Vendored under `./ubi-go`, built from its own Dockerfile.  |
| **redis**           | internal   | Cache for ubi-go.                                                                 |

The models are joblib pickles only Python can load, so they live in the sidecar;
the stats-processor calls it over HTTP. The models are produced by the
[`isac-ml`](https://github.com/alexanderthegreat96/isac-ml) training repo (`train/v8_neural_net_train.py`) and shipped
here under `isac-ai/`.

### ubi-go

[**ubi-go**](https://github.com/alexanderthegreat96/ubi-go) is a separate,
battle-tested service that owns the Ubisoft Connect session. A copy of it lives
under `./ubi-go` and is built by compose from its own Dockerfile — we run it as
an internal sidecar, we do not modify its logic. It reads its configuration from
the stack's single root `.env`, which compose mounts into it, and it caches in
the bundled `redis`. The copy is at upstream commit `ff03cfd`, just before ubi-go
got its own API keys: it is only reachable on the private network, so it does not
need them.

---

## The flow

```
GET /analyze/{platform}/{username}         (stats-processor, the only public port)
      |
      v
  ubi-go /profile      resolve the account's uid
      |
      v
  ubi-go /stats        fetch the raw Division 2 stats for that uid
      |
      v
  stats-processor      flatten -> map -> derive per-hour rates -> build payload
      |
      v
  isac-ai-sidecar      score the payload (the v8 detector)
      |
      v
  verdict (+ stats, combat summary, per-feature deviation report)
```

---

## The public API

```
GET  /health
GET  /analyze/{platform}/{username}
POST /analyze/{platform}/batch        # {"usernames": ["name1", "name2", ...]}
```

### Authentication

Every endpoint except `/health` needs an API key in the `X-Api-Key` header. A
missing or unknown key gets a `401`. Manage keys with make:

```bash
make api-key add NAME=my-bot      # create a key and print it
make api-key list                 # show every key
make api-key remove NAME=my-bot   # delete a key
```

Changes apply immediately, without a restart, and the commands also work while
the stack is down. Keys live in the `api-keys` Docker volume, which
`make docker-purge` keeps (`docker compose down --volumes` does not). They are
stored in plain text, so `list` can show them again.

For a bare-metal `make run-processor`, append `LOCAL=1`; those keys go in
`./data/api-keys.json` (gitignored). `DEVELOPMENT_MODE=true` turns authentication
and rate limiting off.

### Rate limits

Live lookups are limited to protect the Ubisoft accounts: by default 60 players
per minute for each key and 120 for all keys together. An idle key can use its
whole minute at once, then earns lookups back steadily.

- Each username in a batch counts as one lookup. A batch takes up to 50.
- Cached answers are free. `?fresh=1` always counts.
- Over the limit, a single lookup gets a `429` with a `Retry-After` header. A batch
  still answers `200`; the players over the limit carry `"code": 429` and a
  `retryAfter` in seconds.

Counters are in memory and reset when the stats-processor restarts.

### Endpoints

The examples below assume the key is in `$API_KEY`.

`platform` is one of `uplay` (PC), `psn` (PlayStation) or `xbl` (Xbox):

```bash
curl -H "X-Api-Key: $API_KEY" "http://localhost:9875/analyze/uplay/SomePlayer"
curl -H "X-Api-Key: $API_KEY" "http://localhost:9875/analyze/psn/SomePlayer"
curl -H "X-Api-Key: $API_KEY" "http://localhost:9875/analyze/xbl/SomePlayer"
```

Xbox gamertags (and some PSN IDs) can contain **spaces** — URL-encode them in
the path as `%20`:

```bash
# gamertag "My Gamer Tag"
curl -H "X-Api-Key: $API_KEY" "http://localhost:9875/analyze/xbl/My%20Gamer%20Tag"
```

In a batch request the names go in the JSON body, so spaces need no encoding:

```bash
curl -X POST "http://localhost:9875/analyze/xbl/batch" \
  -H "X-Api-Key: $API_KEY" \
  -H 'Content-Type: application/json' \
  -d '{"usernames": ["My Gamer Tag", "Another Tag"]}'
```

Response:

```json
{
  "status": true,
  "data": {
    "username": "SomePlayer",
    "identifier": "<ubisoft-uid>",
    "platform": "uplay",
    "legitimacy": "legit",
    "isCheater": false,
    "shouldReview": false,
    "reviewPriority": null,
    "stats": { "...": "mapped Division 2 stats" },
    "combat": { "...": "per-hour summary" },
    "detection": { "...": "the detector verdict" }
  }
}
```

The batch endpoint scores up to 8 players concurrently and returns one entry per
username, in order; a failure on one does not fail the batch.

```bash
curl -X POST "http://localhost:9875/analyze/uplay/batch" \
  -H "X-Api-Key: $API_KEY" \
  -H 'Content-Type: application/json' \
  -d '{"usernames": ["SomePlayer", "AnotherPlayer", "ghost_who_does_not_exist"]}'
```

Response — one entry per username, in request order. Each carries its own
`status`; a failed lookup (e.g. an unknown username) reports its own `error` and
`code` without sinking the batch:

```json
{
  "status": true,
  "data": [
    {
      "username": "SomePlayer",
      "platform": "uplay",
      "status": true,
      "cached": false,
      "identifier": "<ubisoft-uid>",
      "data": {
        "legitimacy": "legit",
        "isCheater": false,
        "shouldReview": false,
        "reviewPriority": null,
        "stats": { "...": "mapped Division 2 stats" },
        "combat": { "...": "per-hour summary" },
        "detection": { "...": "the detector verdict" }
      }
    },
    {
      "username": "ghost_who_does_not_exist",
      "platform": "uplay",
      "status": false,
      "cached": false,
      "error": "Profile not found",
      "code": 404
    }
  ]
}
```

**Caching.** A successful lookup (player found and scored) is cached in the
shared redis for `CACHE_ANALYZE_DURATION` seconds, keyed by platform + username.
A cache hit skips Ubi-Go and the sidecar entirely and the response carries
`"cached": true`. Errors and unscored results are never cached. If redis is
unreachable the service just scores fresh every time.

Add **`?fresh=1`** to force a live lookup, bypassing the `/analyze` cache read
(ubi-go may still answer from its own stats cache, up to 6h old); the fresh
result still refreshes the cache. Works on both endpoints:

```bash
curl -H "X-Api-Key: $API_KEY" "http://localhost:9875/analyze/uplay/SomePlayer?fresh=1"
curl -X POST "http://localhost:9875/analyze/uplay/batch?fresh=1" \
  -H "X-Api-Key: $API_KEY" \
  -H 'Content-Type: application/json' -d '{"usernames":["a","b"]}'
```

### The verdict

The `detection` object is the v8 detector's envelope. Key fields:

- **`should_flag` / `should_review`** — the two actionable booleans (never both).
- **`verdict`** — e.g. `RULE_FLAG` (the deterministic `headshotsPerHour > 1000`
  rule) or a model/queue outcome.
- **`cheater_percentage`** — a calibrated display `P(cheater)`, 0–100.
- **`confidence_score`** — the review-queue model's ranking score (not a cheat
  probability).
- **`computed`** — a per-feature deviation report (input vs. legit-player
  baseline), the appeal-facing artifact.

Only the stage-1 rule flags automatically; everything else is a ranking for a
human. See the sidecar README for the full envelope.

### Internal: raw-stats scoring

If you already have raw stats and want to score them directly, call the
sidecar's `POST /predict` (or `/predict/batch`) on the internal network —
payload: `timePlayed` in hours, `weaponHits`, `criticalHits`, `headshots`,
`bodyshots`, `headshotKills`, `npcKills`. That is the scoring engine; the
stats-processor simply builds this payload from a Ubi-Go stat card and calls it.

---

## Running it

The project ships a `Makefile`, so the usual flow is:

```bash
cp .env.example .env        # then fill in UBISOFT_ACCOUNTS and REDIS_PASS
make docker-build && make up   # build the images, start the stack
make api-key add NAME=my-bot   # create an API key and print it
make logs                      # follow the console output
```

The first `docker-build` compiles ubi-go (and installs Chromium in its image),
so it takes a few minutes. One `.env` configures everything — the Go service and
the sidecar read it via `env_file`, ubi-go gets it mounted, and redis takes its
password from it. The only published port is the stats-processor:

```bash
curl -H "X-Api-Key: $API_KEY" "http://localhost:9875/analyze/uplay/SomePlayer"
```

### Make targets

| Command                                                            | What it does                                                          |
| ------------------------------------------------------------------ | --------------------------------------------------------------------- |
| `make docker-build`                                                | Build all images.                                                     |
| `make up`                                                          | Start the stack in the background.                                    |
| `make down`                                                        | Stop and remove containers (keeps images/volumes).                    |
| `make restart`                                                     | Restart the stack.                                                    |
| `make logs`                                                        | Follow all service logs.                                              |
| `make logs-processor` / `logs-sidecar` / `logs-ubi` / `logs-redis` | Follow one service's logs.                                            |
| `make ps`                                                          | Show container status.                                                |
| `make console`                                                     | Shell into the stats-processor container.                             |
| `make docker-scope`                                                | Read-only list of what this project owns (containers/images/volumes). |
| `make docker-clean`                                                | `down` + remove the images this project built.                        |
| `make docker-purge`                                                | `docker-clean` + the redis-data volume (destructive; keeps API keys). |
| `make api-key add` / `remove` / `list`                             | Manage API keys; `add` and `remove` take `NAME=my-bot`.               |

For local (no-container) work: `make build`, `make run-processor`,
`make sidecar-run`, plus `make fmt` / `vet` / `test` / `check`. Run `make help`
for the full list. (Every target is also just the underlying
`docker compose …` / `go …` command if you prefer to run those directly.)

---

## Models

`isac-ai/` holds the v8 artifacts the sidecar loads:

```
v8_manifest.json        thresholds, feature lists and SHA-256 checksums
v8_stage2_stage2.pkl    the stage-2 review-ranking model
v8_stats_stage2.json    population medians/MAD/p99 for the deviation report
v8_cheater_scorer.pkl   calibrated whole-dataset P(cheater), display only
```

The manifest carries a SHA-256 for each pickle; loading fails on a mismatch, so
a truncated transfer cannot silently change predictions. To update the models,
retrain in `isac-ml` and copy the new artifacts in. **scikit-learn must match**
the version in `v8_manifest.json` (1.9.0) — the sidecar pins it.

---

## Configuration

Everything lives in one file: copy `.env.example` to `.env`. For the Docker
stack, **only two values are actually yours** — fill those and the rest works
as shipped.

### You must set

| Key                | How to fill it                                                                                                                                                                                                                                           |
| ------------------ | -------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `UBISOFT_ACCOUNTS` | A JSON array (single line) of Ubisoft logins ubi-go signs in with: `[{"email":"a@x.com","password":"..."}, ...]`. Each account must own The Division 2 — the **free trial is enough**. Add several accounts for more throughput and rate-limit headroom. |
| `REDIS_PASS`       | Any strong password. The **same value is used three ways** — the redis container's own password, ubi-go, and the analyzer — so this one key keeps them in sync.                                                                                          |

### Usually left as-is

| Key                                                             | Meaning                                                                                                                        |
| --------------------------------------------------------------- | ------------------------------------------------------------------------------------------------------------------------------ |
| `PROCESSOR_PORT`                                                | The public `/analyze` port (default `9875`).                                                                                   |
| `CACHE_ANALYZE_DURATION`                                        | TTL for a cached `/analyze` response, in seconds (default 6h). Callers can bypass a cached entry with `?fresh=1`.              |
| `DEVELOPMENT_MODE`                                              | `true` **turns off API key authentication and rate limiting** and returns real error bodies. Keep `false` in production.         |
| `RATE_LIMIT_PER_KEY`, `RATE_LIMIT_GLOBAL`                       | Live player lookups per minute, per API key and in total (default 60 / 120). `0` disables a limit.                             |
| `MAX_BATCH_SIZE`                                                | The most usernames one batch request may carry (default 50, `0` = no cap).                                                     |
| `UVICORN_WORKERS`                                               | Worker processes in the ML sidecar; each loads its own copy of the model (throughput vs. memory).                              |
| `MAX_HS_PER_HOUR`, `MIN_…`, `ANTI_CHEAT_MIN_TIME_PLAYED`        | The mechanical pre-filter thresholds applied before the model. Defaults mirror production.                                     |
| `CHROMIUM_CMD`                                                  | Path to Chromium inside the ubi-go image — **do not change**, it matches the installed binary.                                 |
| `REDIS_HOST`, `REDIS_PORT`, `REDIS_GLOBAL_CACHE_KEY`, `CACHE_*` | In-stack redis connection, key prefix and ubi-go cache TTLs. Fine as default.                                                  |

Internal service URLs (`ISAC_AI_SERVICE_URL`, `UBI_GO_URL`) are fixed compose
topology and live in `docker-compose.yml`, not `.env`. For a **bare-metal** run
(no Docker) you'd additionally point those at `localhost` and set `REDIS_HOST`
to wherever your redis actually is.

---

## License

MIT — see [LICENSE.md](LICENSE.md). The vendored [`ubi-go`](https://github.com/alexanderthegreat96/ubi-go)
under `./ubi-go` is a separate project, also MIT licensed.

---

## Disclaimer

Provided for research and demonstration purposes only. Not affiliated with or
endorsed by Ubisoft. The system ranks for human review; the only automatic flag
is a single deterministic rule. The Division 2 is a trademark of Ubisoft.
