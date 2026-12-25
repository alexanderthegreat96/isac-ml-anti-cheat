FROM python:3.12-slim

ENV PYTHONDONTWRITEBYTECODE=1 \
    PYTHONUNBUFFERED=1 \
    ISAC_AI_MODEL_DIR=/models

WORKDIR /app

# Dependencies first, so a code change does not re-resolve the wheel set.
COPY requirements.txt ./
RUN pip install --no-cache-dir -r requirements.txt

COPY cheat_detector.py app.py ./

# The models are mounted rather than baked in: retraining is then a file copy
# and a restart, with no image rebuild.
VOLUME ["/models"]

EXPOSE 9877

# Worker count is configurable because this is a dedicated scorer that fields
# many requests. Each worker loads its own copy of the models, so trade
# throughput against memory with UVICORN_WORKERS (default 2). Shell form, so
# the variable expands at start.
ENV UVICORN_WORKERS=2
CMD uvicorn app:app --host 0.0.0.0 --port 9877 --workers ${UVICORN_WORKERS}
