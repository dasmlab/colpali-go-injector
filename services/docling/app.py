import tempfile
from importlib.metadata import version
from pathlib import Path

import torch

# Docling's image OCR checkpoint is an older pickle. Torch 2.6+ defaults
# torch.load to weights_only=True and refuses it. These weights are the
# pinned Docling models in this image.
_torch_load = torch.load


def _load_docling_checkpoint(*args, **kwargs):
    kwargs["weights_only"] = False
    return _torch_load(*args, **kwargs)


torch.load = _load_docling_checkpoint

from fastapi import FastAPI, Header, HTTPException, Request
from docling.document_converter import DocumentConverter
from docling_core.transforms.chunker.hybrid_chunker import HybridChunker
from docling_core.transforms.chunker.tokenizer.huggingface import HuggingFaceTokenizer
from transformers import AutoTokenizer

DOCLING_VERSION = version("docling")
TOKENIZER_ID = "ibm-granite/granite-embedding-30m-english"
MAX_BODY = 40_000_000
ALLOWED = {".pdf", ".png", ".jpg", ".jpeg"}

hf_tokenizer = AutoTokenizer.from_pretrained(TOKENIZER_ID)
chunker = HybridChunker(
    tokenizer=HuggingFaceTokenizer(tokenizer=hf_tokenizer, max_tokens=450),
    merge_peers=True,
    always_emit_headings=True,
)
converter = DocumentConverter()

app = FastAPI(title="Docling Chunks", version="0.1.0")


def label_of(item) -> str:
    raw = getattr(item, "label", None)
    if raw is None:
        return "text"
    return str(getattr(raw, "value", raw))


def page_of(item) -> int | None:
    for prov in getattr(item, "prov", None) or []:
        page_no = getattr(prov, "page_no", None)
        if page_no:
            return int(page_no)
    return None


def chunk_from_hybrid(chunk) -> dict:
    page = None
    label = "text"
    for item in getattr(chunk.meta, "doc_items", None) or []:
        label = label_of(item)
        found = page_of(item)
        if found is not None:
            page = found
            break
    if page is None:
        raise HTTPException(status_code=422, detail="Docling chunk has no page_no")
    text = chunker.contextualize(chunk=chunk).replace("\xa0", " ").strip()
    return {"page": page, "text": text, "label": label}


def fallback_for_uncovered(doc, covered: set[int]) -> list[dict]:
    # HybridChunker drops a page whose lines are all headings. Keep those
    # headings as chunks. Do not relabel them.
    found: list[dict] = []
    for item in doc.texts:
        page = page_of(item)
        if page is None:
            raise HTTPException(status_code=422, detail="Docling text item has no page_no")
        if page in covered:
            continue
        text = (getattr(item, "text", "") or "").replace("\xa0", " ").strip()
        if not text:
            continue
        found.append({"page": page, "text": text, "label": label_of(item)})
    return found


@app.get("/health")
def health():
    return {"status": "ready", "docling": DOCLING_VERSION, "device": "cpu"}


@app.post("/v1/chunk")
async def chunk(request: Request, x_filename: str = Header(alias="X-Filename")):
    name = Path(x_filename).name
    suffix = Path(name).suffix.lower()
    if suffix not in ALLOWED:
        raise HTTPException(status_code=415, detail=f"unsupported file type {suffix}")
    body = await request.body()
    if not body:
        raise HTTPException(status_code=400, detail="empty body")
    if len(body) > MAX_BODY:
        raise HTTPException(status_code=413, detail="file exceeds 40 MiB")

    with tempfile.TemporaryDirectory() as tmp:
        path = Path(tmp) / name
        path.write_bytes(body)
        result = converter.convert(path)

    chunks: list[dict] = []
    covered: set[int] = set()
    for item in chunker.chunk(dl_doc=result.document):
        produced = chunk_from_hybrid(item)
        if not produced["text"]:
            continue
        chunks.append(produced)
        covered.add(produced["page"])
    chunks.extend(fallback_for_uncovered(result.document, covered))
    chunks = [item for item in chunks if item["text"]]
    return {"document": name, "chunks": chunks}
