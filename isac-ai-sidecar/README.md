# ISAC Anti-Cheat Inference Sidecar

The Go API cannot load the v8 detector: it is a scikit-learn
`HistGradientBoostingClassifier` plus a `CalibratedClassifierCV`, persisted as
joblib pickles that only Python can deserialize. This service keeps those
loaded and answers scoring requests over HTTP.

`cheat_detector.py` is a **verbatim copy** of `classes/CheatDetector.py` from
the Python API. Do not edit it here. Feature construction, the stage-1 rule,
the stage-2 threshold and the deviation report all have to match what the model
was trained on, and the whole point of this service is that there is exactly
one implementation of that logic.

## Endpoints

| Method | Path | Purpose |
| --- | --- | --- |
| `POST` | `/predict` | Score a stat set. |
| `POST` | `/predict/batch` | Score many stat sets in one request (`{"items": [...]}`). |
| `GET` | `/health` | 200 when models are loaded, 503 with the reason otherwise. |
| `GET` | `/manifest` | The loaded manifest, to confirm which model is live. |
| `GET` | `/docs` | Swagger UI. |

### Scoring

```bash
curl -s localhost:9877/predict \
  -H 'Content-Type: application/json' \
  -d '{"timePlayed":500,"weaponHits":2000000,"criticalHits":300000,
       "headshots":180000,"bodyshots":1820000,"headshotKills":40000,
       "npcKills":900000}' | jq
```

`status` reports whether the input could be **scored**, not whether the player
is clean — a confirmed cheater is still `status: true`. Only unscorable input
returns `false`, with HTTP 422.

## Models

The service reads `ISAC_AI_MODEL_DIR` (default `/models`) and expects:

```
v8_manifest.json        thresholds, feature lists and SHA-256 checksums
v8_stage2_stage2.pkl    the stage-2 review-ranking model
v8_stats_stage2.json    population medians/MAD/p99 for the deviation report
v8_cheater_scorer.pkl   calibrated whole-dataset P(cheater), display only
```

The manifest carries a SHA-256 for each pickle and loading fails if one does
not match — that catches a truncated or text-mode transfer, which would
otherwise surface as silently wrong predictions.

`v4`–`v6` artifacts in `isac-ai/` are from earlier model generations. Nothing
loads them; only `v8_manifest.json` is read.

## Running without Docker

```bash
python -m venv venv && . venv/bin/activate   # Windows: venv\Scripts\activate
pip install -r requirements.txt
ISAC_AI_MODEL_DIR=../isac-ai uvicorn app:app --port 9877
```

## Why a sidecar

The alternatives were weighed and rejected:

- **Export the trees to JSON and walk them in Go.** Removes Python entirely,
  but requires a one-time export on a machine with `scikit-learn` 1.9 and makes
  every retrain a two-step process. Any parity bug would silently change who
  gets banned.
- **Port only the stage-1 rule.** Pure Go, but drops the review queue and the
  deviation report, which is what the appeals process reads.

Keeping the model behind HTTP means verdicts stay byte-identical to the Python
API's, and models can be retrained and swapped without touching the Go binary.
