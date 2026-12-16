import torch
import torch.nn.functional as F
from fastapi import FastAPI, HTTPException
from pydantic import BaseModel, Field
from transformers import AutoModel, AutoTokenizer

MODEL_ID = "ibm-granite/granite-embedding-30m-english"
DIMENSIONS = 384

DEVICE = "cuda:0" if torch.cuda.is_available() else "cpu"

tokenizer = AutoTokenizer.from_pretrained(MODEL_ID)
model = AutoModel.from_pretrained(MODEL_ID)
model = model.to(device=DEVICE, dtype=torch.float32).eval()

if int(model.config.hidden_size) != DIMENSIONS:
    raise RuntimeError(
        f"{MODEL_ID} hidden size is {model.config.hidden_size}, expected {DIMENSIONS}"
    )

app = FastAPI(title="Granite Embedding", version="0.1.0")


class EmbedRequest(BaseModel):
    text: str = Field(min_length=1, max_length=8192)


def mean_pool(last_hidden_state: torch.Tensor, attention_mask: torch.Tensor) -> torch.Tensor:
    # Mean of non-padding token states, then one L2-normalized vector.
    mask = attention_mask.unsqueeze(-1).to(dtype=last_hidden_state.dtype)
    summed = (last_hidden_state * mask).sum(dim=1)
    counts = mask.sum(dim=1).clamp(min=1e-9)
    pooled = summed / counts
    return F.normalize(pooled, p=2, dim=1)


@app.get("/health")
def health():
    return {
        "status": "ready",
        "model": MODEL_ID,
        "dimensions": DIMENSIONS,
        "device": DEVICE,
    }


@app.post("/v1/embed")
def embed(payload: EmbedRequest):
    encoded = tokenizer(
        payload.text,
        padding=True,
        truncation=True,
        max_length=512,
        return_tensors="pt",
    ).to(DEVICE)
    with torch.inference_mode():
        hidden = model(**encoded).last_hidden_state
        vector = mean_pool(hidden, encoded["attention_mask"])[0].float()

    if vector.shape[0] != DIMENSIONS or not torch.isfinite(vector).all():
        raise HTTPException(status_code=500, detail="Embedding was not a finite 384-d vector")

    return {
        "model": MODEL_ID,
        "dimensions": DIMENSIONS,
        "embedding": vector.tolist(),
    }
