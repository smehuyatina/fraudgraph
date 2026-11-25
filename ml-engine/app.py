"""Read-only FastAPI service for a previously generated evaluation report."""
import json
import os
from pathlib import Path

from fastapi import FastAPI, HTTPException

default_report = Path(__file__).resolve().parents[1] / "datasets" / "model-evaluation.json"
report_path = Path(os.environ.get("FG_MODEL_REPORT", default_report))
app = FastAPI(title="FraudGraph Offline Evaluation")


@app.get("/healthz")
def health():
    return {"status": "ok"}


@app.get("/evaluation")
def evaluation():
    try:
        return json.loads(report_path.read_text())
    except (OSError, ValueError) as error:
        raise HTTPException(status_code=503, detail="No readable evaluation artifact") from error
