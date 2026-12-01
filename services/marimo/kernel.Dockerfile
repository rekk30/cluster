# Marimo sandbox images (analysis = CPU, gpu = CUDA). Hub launches one per notebook.
# Build: python3 ~/projects/marimo-cluster/ops.py build (reads this file from the repo).
FROM ghcr.io/astral-sh/uv:0.13.0@sha256:cdc6093146eb3ff6a40107b38f008b789e050e77ad87865e381d9917da55a168 AS uv
FROM python:3.12-slim@sha256:a6e34c598f2467ed0e9a8d349809fcd8b5c603269512df273a0bb1784edc11b1 AS analysis
COPY --from=uv /uv /uvx /usr/local/bin/
RUN apt-get update && apt-get install -y --no-install-recommends git ca-certificates libgomp1 procps \
    && rm -rf /var/lib/apt/lists/*
ENV UV_PROJECT_ENVIRONMENT=/opt/marimo/venv VIRTUAL_ENV=/opt/marimo/venv \
    PATH=/opt/marimo/venv/bin:$PATH UV_LINK_MODE=copy \
    UV_CACHE_DIR=/cache/uv HF_HOME=/cache/huggingface \
    PLAYWRIGHT_BROWSERS_PATH=/opt/ms-playwright \
    MARIMO_SKIP_UPDATE_CHECK=1 _MARIMO_APP_OVERLOAD_AUTO_DOWNLOAD=[html] \
    MPLBACKEND=Agg OMP_NUM_THREADS=2 OPENBLAS_NUM_THREADS=2
RUN uv venv /opt/marimo/venv && uv pip install --python /opt/marimo/venv \
    'marimo[recommended]==0.25.1' 'marimo-studio[recommended]==0.3.0' \
    'marimo-lens==0.2.3' 'numpy==2.4.3' 'pandas==3.0.1' \
    'matplotlib==3.10.8' 'scikit-learn==1.8.0' 'transformers==5.19.0' \
    'playwright==1.63.0' 'nbconvert[webpdf]==7.17.1' \
    && uv cache clean
RUN PYTHONDONTWRITEBYTECODE=1 /opt/marimo/venv/bin/python -m playwright install-deps chromium
RUN useradd --uid 1000 --create-home notebook \
    && mkdir -p /workspace /cache/uv /cache/huggingface /opt/ms-playwright \
    && chown -R notebook:notebook /opt/marimo /workspace /cache /opt/ms-playwright
USER notebook
WORKDIR /workspace
RUN python -m playwright install chromium

FROM analysis AS gpu
# CUDA 12.8 wheels retain Turing (sm_75). Verify a real CUDA operation at deployment.
RUN uv pip install --python /opt/marimo/venv 'torch==2.11.0' \
    --index-url https://download.pytorch.org/whl/cu128 \
    && uv cache clean
