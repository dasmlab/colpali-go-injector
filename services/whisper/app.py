import tempfile
from pathlib import Path

from fastapi import FastAPI, HTTPException, Request
from faster_whisper import WhisperModel

# CPU int8 Whisper base English. ColPali keeps the GPU.
MODEL_ID = "base.en"
model = WhisperModel(MODEL_ID, device="cpu", compute_type="int8")

app = FastAPI(title="Whisper Transcript", version="0.1.0")


@app.get("/health")
def health():
    return {"status": "ready", "model": MODEL_ID, "device": "cpu"}


@app.post("/v1/transcribe")
async def transcribe(request: Request):
    body = await request.body()
    if not body:
        raise HTTPException(status_code=400, detail="empty body")
    if len(body) > 20_000_000:
        raise HTTPException(status_code=413, detail="audio exceeds 20 MiB")
    with tempfile.TemporaryDirectory() as tmp:
        path = Path(tmp) / "audio.wav"
        path.write_bytes(body)
        segments, _info = model.transcribe(str(path), language="en", vad_filter=False)
        found = []
        for segment in segments:
            text = segment.text.strip()
            if not text:
                continue
            found.append({
                "start_ms": int(segment.start * 1000),
                "end_ms": int(segment.end * 1000),
                "text": text,
            })
    return {"segments": found}
