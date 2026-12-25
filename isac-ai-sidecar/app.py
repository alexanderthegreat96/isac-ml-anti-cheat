"""
ISAC anti-cheat inference sidecar.

The v8 detector is a scikit-learn HistGradientBoostingClassifier plus a
CalibratedClassifierCV, persisted as joblib pickles. Those can only be loaded
by Python, so the model stays here and the Go API calls this service over HTTP.

cheat_detector.py is a verbatim copy of classes/CheatDetector.py from the
Python API. It is deliberately NOT modified: feature construction, the stage-1
rule, the stage-2 threshold and the deviation report all have to agree exactly
with what the model was trained on, and this service exists precisely so there
is only ever one implementation of that logic.

Contract
--------
POST /predict   {timePlayed, weaponHits, criticalHits, headshots,
                 bodyshots, headshotKills, npcKills}
                -> 200 {status: true,  data: {...}}   scored
                -> 422 {status: false, data: {...}}   could not be scored

GET  /health    -> 200 when the models are loaded, 503 otherwise.
GET  /manifest  -> the loaded manifest, for verifying which model is live.

`status` reports whether the input could be SCORED, not whether the player is
clean: a confirmed cheater is still status=true.
"""

from __future__ import annotations

import logging
import os
from contextlib import asynccontextmanager
from pathlib import Path
from typing import Any, Dict, List, Optional

from fastapi import FastAPI
from fastapi.responses import JSONResponse
from pydantic import BaseModel, Field

from cheat_detector import IsacAntiCheat

logging.basicConfig(
    level=os.getenv("LOG_LEVEL", "INFO").upper(),
    format="%(asctime)s - %(name)s - %(levelname)s - ISAC AI Sidecar: %(message)s",
)
log = logging.getLogger("isac-ai-sidecar")

# Where the v8 artifacts live. In the container this is a mounted volume, so
# retraining is a file copy and a restart rather than a rebuild.
MODEL_DIR = Path(os.getenv("ISAC_AI_MODEL_DIR", "/models"))
MANIFEST = os.getenv("ISAC_AI_MANIFEST", "v8_manifest.json")


class _State:
    """Holds the loaded detector and the reason it failed, if it did."""

    detector: Optional[IsacAntiCheat] = None
    error: Optional[str] = None


state = _State()


def load_detector() -> None:
    """Load the detector once at startup.

    A failure here is recorded rather than raised: the service still starts and
    answers /health with the reason, which is far easier to diagnose than a
    container that exits on boot. The Go side treats an unreachable or
    unhealthy sidecar as "do not score", never as "flag".
    """
    try:
        state.detector = IsacAntiCheat(str(MODEL_DIR), manifest=MANIFEST)
        state.error = None
        log.info(
            "detector loaded from %s (ban_threshold=%s, review_band_floor=%s)",
            MODEL_DIR,
            state.detector.ban_threshold,
            state.detector.band_floor,
        )
    except Exception as exc:  # noqa: BLE001 - reported through /health
        state.detector = None
        state.error = f"{type(exc).__name__}: {exc}"
        log.error("failed to load detector from %s: %s", MODEL_DIR, state.error)


@asynccontextmanager
async def lifespan(_: FastAPI):
    load_detector()
    yield


app = FastAPI(
    title="ISAC Anti-Cheat Inference",
    description=(
        "Scores Division 2 player statistics with the v8 two-stage detector. "
        "Stage 1 is a deterministic rule and is the only thing that can flag "
        "an account automatically; stage 2 ranks accounts for human review."
    ),
    version="8.0",
    lifespan=lifespan,
)


class Stats(BaseModel):
    """The raw statistics the detector scores. Playtime is in HOURS."""

    timePlayed: int = Field(..., description="Hours played.")
    weaponHits: int = Field(..., description="Lifetime weapon hits.")
    criticalHits: int = Field(0, description="Lifetime critical hits.")
    headshots: int = Field(..., description="Lifetime headshots.")
    bodyshots: int = Field(0, description="Lifetime bodyshots; derived when 0.")
    headshotKills: int = Field(0, description="Estimated headshot kills.")
    npcKills: int = Field(0, description="Lifetime NPC kills.")


class BatchStats(BaseModel):
    """A batch of stat sets to score in one request."""

    items: List[Stats] = Field(default_factory=list, description="Stat sets to score.")


@app.get("/health")
def health() -> JSONResponse:
    """Report whether the models are loaded."""
    if state.detector is None:
        return JSONResponse(
            {"status": False, "error": state.error or "detector not loaded"},
            status_code=503,
        )

    return JSONResponse(
        {
            "status": True,
            "model_dir": str(MODEL_DIR),
            "version": state.detector.manifest.get("version", "v8"),
            "ban_threshold": state.detector.ban_threshold,
            "review_band_floor": state.detector.band_floor,
            "missing_stats_files": state.detector.missing_stats,
        }
    )


@app.get("/manifest")
def manifest() -> JSONResponse:
    """Return the loaded manifest, so the live model can be identified."""
    if state.detector is None:
        return JSONResponse(
            {"status": False, "error": state.error or "detector not loaded"},
            status_code=503,
        )
    return JSONResponse({"status": True, "data": state.detector.manifest})


@app.post("/predict")
def predict(stats: Stats) -> JSONResponse:
    """Score one stat set.

    The detector's envelope is returned unchanged. Its `status` decides the
    HTTP code: 200 for a scored verdict, 422 for input that could not be
    scored. Nothing is persisted here.
    """
    if state.detector is None:
        return JSONResponse(
            {"status": False, "error": state.error or "detector not loaded"},
            status_code=503,
        )

    payload: Dict[str, Any] = stats.model_dump()

    try:
        result = state.detector.predict(payload)
    except Exception as exc:  # noqa: BLE001 - surfaced to the caller
        log.exception("scoring failed for payload %s", payload)
        return JSONResponse(
            {
                "status": False,
                "error": f"scoring failed: {type(exc).__name__}: {exc}",
            },
            status_code=500,
        )

    return JSONResponse(result, status_code=200 if result.get("status") else 422)


@app.post("/predict/batch")
def predict_batch(batch: BatchStats) -> JSONResponse:
    """Score many stat sets in one request.

    Each item is scored by the same detector `/predict` uses, so a result here
    is byte-identical to the one a single call would have produced. The reply
    is always HTTP 200 with a `results` list in input order; each entry carries
    its own `status` (false for an item that could not be scored), so one bad
    row never fails the whole batch.
    """
    if state.detector is None:
        return JSONResponse(
            {"status": False, "error": state.error or "detector not loaded"},
            status_code=503,
        )

    results: List[Dict[str, Any]] = []
    for stats in batch.items:
        payload: Dict[str, Any] = stats.model_dump()
        try:
            results.append(state.detector.predict(payload))
        except Exception as exc:  # noqa: BLE001 - surfaced per item
            log.exception("scoring failed for payload %s", payload)
            results.append(
                {
                    "status": False,
                    "error": f"scoring failed: {type(exc).__name__}: {exc}",
                }
            )

    return JSONResponse({"status": True, "results": results}, status_code=200)


@app.get("/")
def index() -> Dict[str, Any]:
    """Describe the service."""
    return {
        "status": True,
        "service": "ISAC Anti-Cheat Inference",
        "endpoints": ["/predict", "/predict/batch", "/health", "/manifest", "/docs"],
    }
