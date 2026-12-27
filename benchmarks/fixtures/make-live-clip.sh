#!/bin/bash
# Build live-clip.mp4: two minutes, with "amber relay token" drawn and spoken at 50s.
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
podman run --rm --volume "${ROOT}:/out:Z" docker.io/library/debian:bookworm-slim bash -c '
set -euo pipefail
apt-get update
apt-get install -y python3-pil fonts-dejavu-core espeak-ng ffmpeg
python3 - << "PY"
from PIL import Image, ImageDraw, ImageFont
font = ImageFont.truetype("/usr/share/fonts/truetype/dejavu/DejaVuSans-Bold.ttf", 42)
# One still per second for 120 seconds. The labeled moment is second 50.
for second in range(120):
    image = Image.new("RGB", (640, 480), "white")
    draw = ImageDraw.Draw(image)
    if 50 <= second < 60:
        draw.text((40, 200), "amber relay token", fill="black", font=font)
    else:
        draw.text((40, 200), "idle frame %d" % second, fill="black", font=font)
    image.save("/tmp/live-%03d.jpg" % second, quality=85)
PY
espeak-ng -s 120 -a 200 -w /tmp/speech.wav "amber relay token"
ffmpeg -y -f lavfi -i anullsrc=r=16000:cl=mono -t 50 /tmp/lead.wav
ffmpeg -y -f lavfi -i anullsrc=r=16000:cl=mono -t 68 /tmp/tail.wav
ffmpeg -y -i /tmp/lead.wav -i /tmp/speech.wav -i /tmp/tail.wav -filter_complex "[0:a][1:a][2:a]concat=n=3:v=0:a=1" -ar 16000 -ac 1 /tmp/live.wav
ffmpeg -y -framerate 1 -i /tmp/live-%03d.jpg -i /tmp/live.wav -c:v libx264 -pix_fmt yuv420p -c:a aac -t 120 /out/live-clip.mp4
ffprobe -v error -show_entries format=duration -of csv=p=0 /out/live-clip.mp4
'
echo "LIVE CLIP READY"
