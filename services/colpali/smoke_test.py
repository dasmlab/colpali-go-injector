import torch
from PIL import Image
from transformers import (
    ColPaliForRetrieval,
    ColPaliProcessor,
    BitsAndBytesConfig,
)

MODEL_ID = "vidore/colpali-v1.3-hf"

assert torch.cuda.is_available(), "CUDA unavailable"

print("GPU:", torch.cuda.get_device_name(0))

quantization = BitsAndBytesConfig(
    load_in_4bit=True,
    bnb_4bit_quant_type="nf4",
    bnb_4bit_use_double_quant=True,
    bnb_4bit_compute_dtype=torch.float16,
)

print("Loading ColPali model...")

model = ColPaliForRetrieval.from_pretrained(
    MODEL_ID,
    quantization_config=quantization,
    dtype=torch.float16,
    device_map={"": 0},
    attn_implementation="eager",
).eval()

processor = ColPaliProcessor.from_pretrained(MODEL_ID)

image = Image.new("RGB", (768, 1024), "white")

with torch.inference_mode():
    page = processor(images=[image], return_tensors="pt").to("cuda")
    embeddings = model(**page).embeddings

assert torch.isfinite(embeddings).all()

print("Embedding shape:", embeddings.shape)
print("Peak VRAM allocated GiB:",
      round(torch.cuda.max_memory_allocated() / 1024**3, 2))
print("COLPALI INFERENCE PASSED")
