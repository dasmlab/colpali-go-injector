import array
import io
import sys
import threading
import time

import torch
from PIL import Image, UnidentifiedImageError
from fastapi import FastAPI, HTTPException, Body, Request
from fastapi.responses import Response
from pydantic import BaseModel, Field
from transformers import (
    ColPaliForRetrieval,
    ColPaliProcessor,
    BitsAndBytesConfig,
)

MODEL_ID = "vidore/colpali-v1.3-hf"
DEVICE = "cuda:0"
MAX_IMAGE_BYTES = 20 * 1024 * 1024
MAX_IMAGE_PIXELS = 20_000_000

assert torch.cuda.is_available(), "CUDA unavailable"

print("GPU:", torch.cuda.get_device_name(0))
print("Loading model:", MODEL_ID)

quantization = BitsAndBytesConfig(
    load_in_4bit=True,
    bnb_4bit_quant_type="nf4",
    bnb_4bit_use_double_quant=True,
    bnb_4bit_compute_dtype=torch.float16,
)

model = ColPaliForRetrieval.from_pretrained(
    MODEL_ID,
    quantization_config=quantization,
    dtype=torch.float16,
    device_map={"": 0},
    attn_implementation="eager",
).eval()

processor = ColPaliProcessor.from_pretrained(
    MODEL_ID,
)

gpu_lock = threading.Lock()

app = FastAPI(
    title="ColPali Inference Service",
    version="0.1.0",
    description="GPU-accelerated visual document retrieval",
)


class QueryRequest(BaseModel):
    text: str = Field(min_length=1, max_length=4096)


def wants_float32(request: Request) -> bool:
    accept = request.headers.get("accept", "")
    return "application/octet-stream" in accept and "application/json" not in accept


def generate_embeddings(request: Request, batch, embedding_type):
    started = time.perf_counter()

    with gpu_lock, torch.inference_mode():
        batch = batch.to(DEVICE)
        embeddings = model(**batch).embeddings[0]

        if not torch.isfinite(embeddings).all().item():
            raise HTTPException(
                status_code=500,
                detail="Non-finite embeddings generated",
            )

        embeddings = embeddings.float().cpu().contiguous()

    vectors, dimensions = embeddings.shape
    duration_ms = round((time.perf_counter() - started) * 1000, 2)
    if wants_float32(request):
        # inference-mode tensors cannot call numpy(); pack from the Python floats
        values = array.array("f", embeddings.flatten().tolist())
        if sys.byteorder != "little":
            values.byteswap()
        body = values.tobytes()
        return Response(
            content=body,
            media_type="application/octet-stream",
            headers={
                "X-Model": MODEL_ID,
                "X-Type": embedding_type,
                "X-Vectors": str(int(vectors)),
                "X-Dimensions": str(int(dimensions)),
                "X-Duration-Ms": str(duration_ms),
            },
        )

    return {
        "model": MODEL_ID,
        "type": embedding_type,
        "vectors": int(vectors),
        "dimensions": int(dimensions),
        "duration_ms": duration_ms,
        "embeddings": embeddings.tolist(),
    }


@app.get("/health")
def health():
    return {
        "status": "ready",
        "model": MODEL_ID,
        "device": DEVICE,
        "gpu": torch.cuda.get_device_name(0),
        "vram_allocated_mib": round(
            torch.cuda.memory_allocated() / 1024**2, 2
        ),
        "vram_reserved_mib": round(
            torch.cuda.memory_reserved() / 1024**2, 2
        ),
    }


@app.get("/v1/models")
def models():
    return {
        "models": [
            {
                "id": MODEL_ID,
                "type": "multivector",
                "dimensions": 128,
                "quantization": "nf4",
                "precision": "float16",
                "device": DEVICE,
                "attention": "eager",
            }
        ]
    }


@app.post("/v1/embed/query")
def embed_query(payload: QueryRequest, request: Request):
    batch = processor(
        text=[payload.text],
        return_tensors="pt",
    )

    return generate_embeddings(request, batch, "query")


@app.post("/v1/embed/image")
def embed_image(
    request: Request,
    image: bytes = Body(media_type="application/octet-stream"),
):
    if len(image) > MAX_IMAGE_BYTES:
        raise HTTPException(
            status_code=413,
            detail="Image exceeds maximum upload size",
        )

    try:
        with Image.open(io.BytesIO(image)) as source:
            if source.width * source.height > MAX_IMAGE_PIXELS:
                raise HTTPException(
                    status_code=413,
                    detail="Image dimensions exceed limit",
                )

            page = source.convert("RGB")

    except (UnidentifiedImageError, OSError, ValueError):
        raise HTTPException(
            status_code=400,
            detail="Invalid image",
        )

    batch = processor(
        images=[page],
        return_tensors="pt",
    )

    return generate_embeddings(request, batch, "image")


print("ColPali inference service ready")
