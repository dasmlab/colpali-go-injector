#!/bin/bash
# Rebuild lab-clip.mp4 and lab-clip-audio.wav.
# The pictures and the spoken line are generated here and committed.
# The injector image does not run this script.
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
podman run --rm --volume "${ROOT}:/out:Z" docker.io/library/debian:bookworm-slim bash -c '
set -euo pipefail
apt-get update
apt-get install -y python3-pil fonts-dejavu-core espeak-ng ffmpeg
python3 - << "PY"
from PIL import Image, ImageDraw, ImageFont
font = ImageFont.truetype("/usr/share/fonts/truetype/dejavu/DejaVuSans-Bold.ttf", 48)
frames = [
    (1, "OpenShift GPU frame"),
    (2, "Qdrant MaxSim frame"),
    (3, "pgvector hybrid frame"),
]
for number, phrase in frames:
    image = Image.new("RGB", (640, 480), "white")
    draw = ImageDraw.Draw(image)
    draw.text((40, 200), phrase, fill="black", font=font)
    image.save(f"/out/lab-frame-{number}.jpg", quality=90)
PY
espeak-ng -s 110 -a 200 -w /tmp/speech.wav "open the door"
ffmpeg -y -f lavfi -i anullsrc=r=16000:cl=mono -t 0.8 /tmp/lead.wav
ffmpeg -y -f lavfi -i anullsrc=r=16000:cl=mono -t 1.2 /tmp/tail.wav
ffmpeg -y -i /tmp/lead.wav -i /tmp/speech.wav -i /tmp/tail.wav -filter_complex "[0:a][1:a][2:a]concat=n=3:v=0:a=1" -ar 16000 -ac 1 /out/lab-clip-audio.wav
ffmpeg -y -framerate 1 -i /out/lab-frame-%d.jpg -i /out/lab-clip-audio.wav -c:v libx264 -pix_fmt yuv420p -c:a aac -t 3 /out/lab-clip.mp4
ffprobe -v error -select_streams v:0 -show_entries stream=codec_name -of csv=p=0 /out/lab-clip.mp4
'
rm -f "${ROOT}/lab-frame-1.jpg" "${ROOT}/lab-frame-2.jpg" "${ROOT}/lab-frame-3.jpg"
echo "LAB CLIP READY"
