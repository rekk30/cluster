import os
import time
from typing import Any

import onnxruntime as ort
from fastapi import FastAPI
from fastapi.responses import Response
from flashrank import Ranker, RerankRequest
from prometheus_client import CONTENT_TYPE_LATEST, Counter, Gauge, Histogram, generate_latest
from pydantic import BaseModel, Field


MODEL_ALIASES = {
    "ms-marco-MiniLM-L12-v2": "ms-marco-MiniLM-L-12-v2",
}

REQUESTED_MODEL = os.getenv("FLASHRANK_MODEL", "ms-marco-MiniLM-L12-v2")
MODEL_NAME = MODEL_ALIASES.get(REQUESTED_MODEL, REQUESTED_MODEL)
CACHE_DIR = os.getenv("FLASHRANK_CACHE_DIR", "/models")
VARIANT = os.getenv("FLASHRANK_VARIANT", "cpu")

app = FastAPI(title="FlashRank Reranker", version="1.0.0")
ranker: Ranker | None = None
loaded_at: float | None = None

RERANK_REQUESTS = Counter("flashrank_rerank_requests_total", "Total rerank requests")
RERANK_DOCUMENTS = Histogram(
    "flashrank_rerank_documents",
    "Documents per rerank request",
    buckets=(0, 1, 2, 5, 10, 20, 50, 100, 200, 500),
)
RERANK_SECONDS = Histogram(
    "flashrank_rerank_seconds",
    "Time spent reranking documents",
    buckets=(0.005, 0.01, 0.025, 0.05, 0.1, 0.25, 0.5, 1, 2.5, 5, 10),
)
MODEL_LOAD_SECONDS = Gauge("flashrank_model_load_seconds", "Model startup load time")


class Document(BaseModel):
    id: str | None = None
    title: str | None = None
    url: str | None = None
    text: str | None = None
    content: str | None = None


class RerankPayload(BaseModel):
    query: str
    documents: list[Document] = Field(default_factory=list)
    limit: int | None = None


def jsonable(value: Any) -> Any:
    if hasattr(value, "item"):
        return value.item()
    if isinstance(value, dict):
        return {key: jsonable(item) for key, item in value.items()}
    if isinstance(value, list):
        return [jsonable(item) for item in value]
    return value


@app.on_event("startup")
def load_model() -> None:
    global ranker, loaded_at
    started = time.perf_counter()
    ranker = Ranker(model_name=MODEL_NAME, cache_dir=CACHE_DIR)
    loaded_at = time.perf_counter() - started
    MODEL_LOAD_SECONDS.set(loaded_at)


@app.get("/health")
def health() -> dict[str, Any]:
    return {
        "ok": ranker is not None,
        "variant": VARIANT,
        "requested_model": REQUESTED_MODEL,
        "model": MODEL_NAME,
        "cache_dir": CACHE_DIR,
        "startup_load_seconds": loaded_at,
        "onnx_available_providers": ort.get_available_providers(),
        "onnx_device": ort.get_device(),
    }


@app.get("/")
def root() -> dict[str, Any]:
    return {
        "service": "flashrank-reranker",
        "model": MODEL_NAME,
        "variant": VARIANT,
        "endpoints": {
            "health": "GET /health",
            "metrics": "GET /metrics",
            "rerank": "POST /rerank",
        },
    }


@app.get("/metrics")
def metrics() -> Response:
    return Response(generate_latest(), media_type=CONTENT_TYPE_LATEST)


@app.post("/rerank")
def rerank(payload: RerankPayload) -> dict[str, Any]:
    if ranker is None:
        raise RuntimeError("ranker is not loaded")

    RERANK_REQUESTS.inc()

    passages = []
    for index, document in enumerate(payload.documents):
        text = document.text or document.content or ""
        if document.title:
            text = f"{document.title}\n{text}"
        passages.append({
            "id": document.id or str(index),
            "text": text,
            "meta": {
                "title": document.title,
                "url": document.url,
            },
        })

    started = time.perf_counter()
    results = ranker.rerank(RerankRequest(query=payload.query, passages=passages))
    elapsed = time.perf_counter() - started
    RERANK_DOCUMENTS.observe(len(passages))
    RERANK_SECONDS.observe(elapsed)

    if payload.limit is not None:
        results = results[:payload.limit]

    return {
        "variant": VARIANT,
        "requested_model": REQUESTED_MODEL,
        "model": MODEL_NAME,
        "count": len(passages),
        "elapsed_ms": round(elapsed * 1000, 3),
        "results": jsonable(results),
    }
