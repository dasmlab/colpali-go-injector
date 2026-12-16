# Next plans

These five plans are the scope of the 0.0.2 release. 0.0.1 already renders a PDF, embeds pages with ColPali on the GPU, stores multivectors in Qdrant, stores page text and a CPU Granite vector in Postgres, and has a Docs2DB hit file for the same three questions. Every mode scored 1.000 on that fixture. That number stays in the README as the wiring check. 0.0.2 does not replace it.

```mermaid
flowchart LR
  p3["Plan 3\nGranite device"]
  p2["Plan 2\nDocling"]
  p5["Plan 5\nH.264 and media"]
  p4["Plan 4\nQuadlet install"]
  p1["Plan 1\nLarger corpus"]
  p3 --> p2
  p2 --> p5
  p3 --> p4
  p2 --> p4
  p5 --> p4
  p4 --> p1
```

Plan 3 freezes the Granite device before any unit file or results caption copies it. Plan 2 rewrites ingest around Docling chunks. Plan 5 adds H.264 on that ingest, so the video branch is not written twice. Plan 4 installs Quadlet once, after those containers exist. Plan 1 scores PDFs only, on the settled stack, and is the release table.

Shared rules:

- Rootless Podman. Go compiles only inside `deploy/Containerfile`.
- One ColPali process. The worker keeps `--device nvidia.com/gpu=all --security-opt=label=disable --userns=host --user 0:0`.
- Do not set `HF_HUB_OFFLINE`.
- SELinux stays enforcing.
- Document id stays the file base name. PDF page numbers and video sample indexes are both 1-based. The scorer in `benchmarks/score` stays the metric definition.
- Docs2DB is a PDF comparison. Video and audio never enter that hit file or that README table.

## Plan 1. A corpus that can differ

### Outcome

A second results table, beside the 0.0.1 wiring check, on a corpus where a wrong page is possible. The table has Recall@5, MRR, and nDCG@5 for injector visual, text, dense, and fused, and the same three numbers for Docs2DB. It also has query latency p50 and p95, and ingest pages per second. The Granite rows use whatever device Plan 3 froze, and the caption says so.

### Starting point

`benchmarks/fixtures/lab-notes.pdf` is three text pages. Each question uses words from one page, so full-text, Granite, ColPali, and Docs2DB all rank that page first. `benchmarks/score` already computes Recall@K, MRR, and nDCG@K from `{document, page}` hits. `bench` prints averages and does not record latency. Docs2DB writes `benchmarks/results/docs2db.jsonl` and the injector bench does not read that file.

### Corpus

Build `benchmarks/fixtures/corpus-v1/` as PDFs plus one `questions.jsonl`. Target size is about 30 pages across at least five documents, with about 20 questions. Roughly half the pages are prose. The other half are tables, diagrams, or slides, where the words on the page are a weak hint and the picture is the signal. Each question has one to three relevant pages. A question whose answer is only in a diagram is required, and so is a question whose answer is only in a sentence. Document ids are the file base names, the same rule as `lab-notes.pdf`.

Hand-label the questions in the same JSON shape as `benchmarks/fixtures/questions.jsonl`. Keep the three lab-notes questions as a smoke file. Do not mix them into the corpus-v1 average.

Do not download a private corpus. If a public Red Hat document set is used, record the URL and the commit or publication date in `benchmarks/fixtures/corpus-v1/README.md`. A synthetic set drawn for this repo is acceptable for v1, because the labels are then certain. PDFs only. `lab-clip.mjpeg` and the H.264 clip from Plan 5 stay out of this average.

### What the bench records

Extend `bench` so one run writes `benchmarks/results/injector.jsonl` in the same hit shape Docs2DB already uses, plus the mode name. Time each query around the embed and the store calls. Print p50 and p95 in milliseconds for visual, text, dense, and fused. Time ingest separately and print pages per second as embedded pages divided by wall time. Print skipped pages beside that rate. A skipped page must not inflate it. Docs2DB's ingest time is printed on its own line. The two rates are not merged.

Score Docs2DB with the same Go functions. Add a path that reads `benchmarks/results/docs2db.jsonl` and the corpus questions, and prints the same three metrics. That step compiles inside the injector image. It does not run Docs2DB itself. `benchmarks/docs2db/run.sh` gains a corpus directory argument and still refuses ports 5432, 6333, and 8000.

### Steps

1. Add the corpus files and the question file. Review that every relevant page exists in a PDF.
2. Teach `bench` to take `QUESTIONS` and to write the hit file and the latency lines. Prove it on `lab-notes.pdf` first. The 1.000 scores must still match 0.0.1.
3. Ingest the corpus once ColPali, Qdrant, Postgres, and Granite are up. Confirm Qdrant point count and Postgres chunk count.
4. Run `bench` and save the injector hit file.
5. Run Docs2DB on the same directory and score its hit file.
6. Put both tables in the README only after both files exist. Keep the 0.0.1 table labeled as the wiring check.

### Gates

- Lab-notes replay still prints Recall@5 1.000, MRR 1.000, nDCG@5 1.000 for visual, text, dense, and fused.
- Corpus questions have at least one relevant page, and that page is inside the ingested set.
- Injector and Docs2DB hit files use `{document, page, score}` with 1-based pages.
- The README table names the device from Plan 3 and the chunker from Plan 2.
- No sentence in the README says one system is better unless both hit files are in the tree.

### Risks

A prose-only corpus will repeat the wiring check. The diagram questions are what make the visual arm meaningful. Docs2DB on a larger set will download Docling and Granite weights into `$HOME/.cache/docs2db` and will take the CPU for a long time. It must keep `CUDA_VISIBLE_DEVICES` empty unless Plan 3 has already moved that run to the GPU. Ingest stays serial on the ColPali lock. Pages per second will be low. Publish it anyway, with the skip count beside it.

### Out of scope

ViDoRe leaderboard submission, query rewriting, and a learned fusion weight. Fusion stays reciprocal rank fusion with k=60.

## Plan 2. Docling in this repo

### Outcome

The injector's text arm asks a Docling container for chunks. Each chunk has the source file name, a 1-based page, and the text that Granite embeds. The visual arm is unchanged: Poppler renders the page, ColPali embeds the PNG, Qdrant stores the multivector. A page can own more than one chunk. The lab-notes bench still names the right page.

### Starting point

`internal/render` runs `pdftotext` and stores one `chunks` row per page. The primary key is `document:page`. `chunks.embedding` is `vector(384)`. Docs2DB already runs Docling 2.157.0 on `lab-notes.pdf`, and that converter labeled every line as a section header. HybridChunker then emitted no body chunks until `benchmarks/docs2db/run.sh` relabeled the longer lines. This repo does not contain a Docling service.

### Service

Add `services/docling/` and `deploy/docling/up.sh`.

- Image `localhost/docling:0.1` from UBI 9 Python.
- Container name `docling`, network `colpali`, publish `127.0.0.1:8089:8080`.
- CPU only. No NVIDIA device. Cache at `$HOME/.cache/docling` mounted on `/models` with `HF_HOME=/models` and `:Z`.
- `GET /health` returns ready plus the Docling version.
- `POST /v1/chunk` accepts a PDF body and returns JSON: `document` (file name), and `chunks[]` of `page`, `text`, and `label`.

Page comes from Docling provenance, not from a line counter. Empty text is dropped. The service does not embed and does not call ColPali.

### Injector and schema

`deploy/postgres/init.sql` grows an `ordinal integer not null default 0` column for new databases. The lab cluster already has rows, so `deploy/postgres/up.sh` applies that `ADD COLUMN IF NOT EXISTS` and does not rebuild the primary key in place. On the next ingest of a document, the injector deletes that document's chunk rows and inserts `document:page:ordinal`. Old ids of the form `document:page` disappear for files that are ingested again. `page` stays the column the scorer joins on.

Ingest calls Docling after Poppler for PDFs. Image hashing still decides whether ColPali and Qdrant run. Chunks for that document are replaced whenever ingest runs, because a chunker change must not be stuck behind an unchanged PNG hash. Granite embeds each chunk. Qdrant still stores one multivector per page, not per chunk.

`bench` text search and dense search return the chunk's document and page. Two chunks on the same page collapse to one hit at the best score before Recall@K, so a page is not counted twice.

### The section-header trap

On `lab-notes.pdf`, a default Docling convert can mark the body sentence as a heading. The service records the label it actually produced. If a page has a heading and no body text, the service keeps the heading text as a chunk and sets `label` to the Docling label, and the injector logs that page. The bench can still match the page. The corpus in Plan 1 must include pages where this fallback is not what makes the text arm win. A later fixture change that uses a smaller body font can retire the fallback. Do not copy the Docs2DB relabel hack into this service.

### Steps

1. Build the Docling image and prove `/health` and a chunk list for `lab-notes.pdf` from the host.
2. Apply the schema change on `colpali-pg`. Existing three rows gain ordinal 0.
3. Point ingest at `DOCLING_URL`, default `http://docling:8080` on the bridge. From the host the same port is `127.0.0.1:8089`.
4. Re-ingest `lab-notes.pdf`. Images skip. Chunks and Granite vectors refresh.
5. Re-run `bench`. Visual stays 1.000. Text and dense still put each question on its page.
6. Add the container flags to the Quadlet plan so Plan 4 does not install a set that forgets Docling.

### Gates

- `DOCLING CHUNKS READY` after `up.sh`, with at least one chunk on each of the three lab-notes pages.
- `INGEST COMPLETE` with `skipped=3` for the images and a non-zero chunk count.
- `BENCHMARK SCORED` with visual, text, and dense each ranking the labeled page first.
- Chunk ids are unique. Page numbers in Postgres match the PDF page a person sees.

### Risks

Docling's layout weights are large and the first start will be slow. Keep them out of `$HOME/.cache/colpali`. Layout models can want a GPU. This plan leaves them on CPU so the ColPali process keeps the card. If a page's provenance has no `page_no`, the chunk is rejected and ingest fails that file instead of storing page 0.

### Out of scope

Contextual chunk text from an LLM, WatsonX, and Ollama. Chunk text is the Docling text. Docs2DB's own runner can keep `--skip-context` until someone runs a local model on purpose.

## Plan 3. Where Granite runs

### Outcome

A written device choice for Granite 30M, used by the injector and by the Docs2DB embed step, before Plan 1 publishes a table. Either Granite runs on the RTX 3060 next to ColPali, or it stays on CPU and every results row says CPU.

### Starting point

`services/granite` loads `ibm-granite/granite-embedding-30m-english` in float32, mean-pools, L2-normalizes, and serves 384-d vectors on `127.0.0.1:8088`. `deploy/granite/up.sh` passes no GPU flags. ColPali on the same card is 4-bit and holds about 2.2 GiB of 6 GiB. The Docs2DB runner sets `CUDA_VISIBLE_DEVICES` empty and casts bfloat16 to float32 before `numpy()` in the local clone.

Granite 30M is small. It may fit beside ColPali. That is a measurement, not an assumption.

### Experiment

Change only the Granite container first. Add the same GPU flags the ColPali worker uses, and set the process to CUDA when `torch.cuda.is_available()` is true. Health grows a `device` field, `cpu` or `cuda:0`.

Leave the CPU container `granite` running on `127.0.0.1:8088`. The experiment is a second container, `granite-gpu`, published on `127.0.0.1:8087`, with the ColPali GPU flags. It does not use `--replace` against `granite`.

Run it while `colpali-api` is already up:

1. Record `nvidia-smi` memory before `granite-gpu` starts.
2. Start `granite-gpu`. Wait for its health.
3. Record memory again. POST one sentence. Confirm 384 finite values.
4. POST the same sentence to the CPU container. Cosine similarity is the parity check. Adopt at or above 0.99. A value at or above 0.999 is the target. Below 0.99, keep CPU.
5. Call `GET /health` on ColPali. It must stay ready. Embed one query through Gin. It must still return 20 by 128.

Adopt GPU only if those checks pass and allocated memory stays under 5.5 GiB so the card has headroom for a page embed. Then stop `granite-gpu`, replace `granite` with the GPU flags, and remove the extra publish. If `granite-gpu` exits, if ColPali returns a non-ready health, or if memory crosses that line, remove `granite-gpu` and leave `granite` on CPU. Record the `nvidia-smi` numbers in `docs/LAB.md` either way.

### Docs2DB

If the injector adopts GPU, the Docs2DB embed step may use CUDA too, and only that step. Ingest and chunk stay on CPU. The runner's blanket `CUDA_VISIBLE_DEVICES=""` becomes "empty during ingest and chunk, unset during embed" when the lab choice is GPU. The bfloat16 cast stays, because that bug is dtype handling, not device handling. If the injector stays on CPU, the Docs2DB runner stays on CPU for every step.

### Steps

1. Add `device` to Granite health without changing the default `up.sh` yet.
2. Run the five-point experiment from a one-off `podman run`, not from a rewritten unit.
3. Either fold the GPU flags into `deploy/granite/up.sh` or leave the file as it is and write the rejection in `docs/LAB.md`.
4. Re-embed the six existing chunks if the device changes, then replay the lab-notes bench. Rank order must stay page 1, 2, 3 for q1, q2, q3.
5. Mirror the choice in `benchmarks/docs2db/run.sh` and in the README results caption.

### Gates

- Health reports the device that actually ran the forward pass.
- When a GPU vector exists, its cosine similarity with the CPU vector for the same sentence is at least 0.99.
- ColPali health stays ready during the Granite load.
- The README caption matches `up.sh`. A GPU caption with a CPU container is a failed gate.

### Risks

bitsandbytes and the ColPali process already own the card. A second process that also initializes CUDA can fragment the 6 GiB even when the weights are small. The memory cap is the protection. Do not try a larger Granite checkpoint on this card. Do not stop `colpali-api` to make the experiment look green.

### Out of scope

TensorRT, a shared GPU inference server, and moving ColPali to CPU. ColPali stays on the GPU.

## Plan 4. Quadlet on this VM

### Outcome

After a reboot, or after `systemctl --user restart`, the bridge and the long-running containers come back without a person running the shell scripts. Gin answers on `127.0.0.1:8000`, Qdrant has collection `pages`, Postgres has the tables, Granite answers on `127.0.0.1:8088`, and the injector still starts only when someone asks it to.

### Starting point

Templates live in `deploy/quadlet/` and are not installed. They cover the network, `colpali-api`, `colpali-gateway`, `qdrant`, `colpali-pg`, and a manual oneshot injector. They do not cover Granite or Docling. Podman 6.1.4's generator adds `--rm` and `--sdnotify=conmon` and those keys cannot be turned off. The Qdrant unit does not create collection `pages`. The Postgres unit mounts init SQL only for an empty data directory. User linger is not enabled in these files. `%h` expands for the user manager, so the units belong in `~/.config/containers/systemd/`, not in `/etc/containers/systemd`.

### Units to add before install

`granite.container` copies `deploy/granite/up.sh`: image `localhost/granite-embed:0.1`, network `colpali`, publish `127.0.0.1:8088:8080`, `HF_HOME=/models`, volume `%h/.cache/granite:/models:Z`, no GPU flags unless Plan 3 adopted them. `CgroupsMode=enabled`. `[Install]` wanted by `default.target`.

`docling.container` matches Plan 2: port `127.0.0.1:8089:8080`, volume `%h/.cache/docling:/models:Z`, no GPU. `whisper.container` matches Plan 5: CPU only, port `127.0.0.1:8090:8080`, volume `%h/.cache/whisper:/models:Z`. 0.0.2 installs both with the others. There is no earlier install that omits them.

`qdrant-init.container` is a oneshot on the `colpali` network that starts after `qdrant.service`. It creates collection `pages` if it is missing, by calling `http://qdrant:6333` from inside the network. Host `127.0.0.1:6333` is the wrong address for that container. The collection is size 128, cosine, multivector comparator `max_sim`, with payload indexes on `document_id`, `page`, `sha256`, and `model`. A second start is a no-op. This replaces the post-start half of `deploy/qdrant/up.sh` for the reboot path. The script can remain for a first manual boot.

Postgres keeps the current unit. Document that a schema change, including Plan 2's ordinal column, is applied by `deploy/postgres/up.sh` against the running cluster. The entrypoint mount will not replay it.

`injector.container` stays without `[Install]`. `Exec` remains `connect` unless a person edits it for `ingest` or `bench`.

### Install

Do this as user `dasm`, not as root, and not with `sudo podman`.

1. `loginctl enable-linger dasm` so the user manager runs after logout and after reboot.
2. Copy the unit files to `~/.config/containers/systemd/`.
3. `systemctl --user daemon-reload`.
4. `systemctl --user enable --now colpali-api.service colpali-gateway.service qdrant.service colpali-pg.service granite.service docling.service whisper.service`.
5. `systemctl --user start qdrant-init.service`.
6. Do not enable `injector.service`.

Images must already exist locally (`podman build` from the scripts) before the first start, because the API unit uses `Pull=never` for the local ColPali image. A missing image is a failed start, not a pull from a registry.

### Gates

- `systemctl --user status` shows the long-running services active.
- `curl -fsS http://127.0.0.1:8000/health` returns ColPali ready.
- `curl -fsS http://127.0.0.1:6333/collections/pages` shows the MaxSim collection.
- `pg_isready` inside `colpali-pg` succeeds and `\dt` lists `documents` and `chunks`.
- `curl -fsS http://127.0.0.1:8088/health` returns Granite ready and the device from Plan 3.
- `curl -fsS http://127.0.0.1:8089/health` returns Docling ready.
- `curl -fsS http://127.0.0.1:8090/health` returns whisper ready on CPU.
- `systemctl --user start injector.service` prints `COLPALI INJECTOR CONNECTED` in the journal and returns to inactive.
- After `systemctl --user restart` of the set, the same checks pass without rerunning the shell `up.sh` scripts.

A full machine reboot is the last check, done when a person is ready to take the VM down. The restart gate is enough to call the units installed.

### Risks

`--rm` from the generator removes the container on stop. Named volumes are host binds, so the data stays. A failed SELinux label on those binds looks like a permission error inside Postgres or Qdrant. If that happens, add `:Z` on the Postgres volumes and `SecurityLabelDisable=true` only where `up.sh` already uses it. Do not disable SELinux. Linger requires a login session once so `enable-linger` is allowed. If linger is refused, the units still work while the user is logged in, and the README says so.

### Out of scope

Applying `deploy/k8s/`. Those manifests wait for a cluster. They gain Granite and Docling in the same edit that installs Quadlet, as files only. `kubectl apply` is not part of 0.0.2.

Install waits until Plans 2, 3, and 5 have images. Installing earlier would write a Granite unit with the wrong device and omit Docling.

## Plan 5. H.264 and the rest of the media path

### Outcome

The injector accepts an H.264 file in an MP4 container, samples frames, and embeds each frame through the ColPali image route already used for PDFs and for `lab-clip.mjpeg`. The words on the frame and the words spoken over it become the chunk text, so text search and Granite can rank the same sample the picture ranked. Motion JPEG still ingests with no ffmpeg. A waveform is not embedded. None of these files enter the Docs2DB table.

### Starting point

`internal/render/video.go` splits a concatenated JPEG stream. Ingest calls it for `.mjpeg`, `.mjpg`, and `.avi`. `benchmarks/fixtures/lab-clip.mjpeg` is three JPEG frames and already embedded (1030 vectors each). UBI 9 minimal has no `ffmpeg` package. `repoquery` on that image returned no `ffmpeg` and no `ffmpeg-free`. An H.264 MP4 has no bare JPEG markers, so the current splitter cannot read it. ColPali embeds a page image and a text query. It does not embed a waveform.

### Frame extraction

The injector image gains a static `ffmpeg` binary copied from a pinned image stage in `deploy/Containerfile`. The pin is a digest, written next to the stage, so a tag move cannot change the binary. The gateway stage stays UBI micro and does not get ffmpeg. The injector stage stays UBI minimal plus Poppler, with ffmpeg added beside it.

For `.mp4` and `.m4v`, ingest runs ffmpeg and then the existing image path:

- Sample 1 frame per second.
- Scale the frame so the long side is 768 pixels. That stays under the API limit of 20 million pixels.
- Cap the clip at 8 frames. A longer file embeds the first 8 seconds and the log says the cap fired.
- Write each frame as a JPEG. Hash it. Skip ColPali and Qdrant when the hash is already in the manifest.
- Document id is the file base name. The sample index is the 1-based `page` the scorer already understands. Payload also stores `timestamp_ms` so a frame is not mistaken for a PDF page in the Qdrant record. The scorer ignores unknown payload fields.

`.mjpeg` and `.mjpg` keep the pure-Go splitter so a machine can still demo video if the ffmpeg stage fails to copy. `.avi` stays on that splitter only when the file is motion JPEG. An H.264 AVI is rejected with the mp4 message: use `.mp4`.

A lone `.png` or `.jpg` ingests as one sample, page 1, through the same image route. That closes the gap between "PDF page" and "picture file" without a new model.

### Text beside a frame

Do not store `frame N at T ms` and do not embed that string with Granite. A timestamp is not the content of the picture.

After ffmpeg writes the JPEG, ingest sends that JPEG to the Docling service from Plan 2, the same client a PDF page uses. Docling's OCR text is the chunk. A lone PNG or JPEG takes the same call. An empty OCR result writes no chunk and Granite is not called. The log line says `text=empty` for that sample. The visual point is still stored.

A caption model that describes a photo with no writing is a second vision model on this card. It is not in 0.0.2. The fixture frames carry real words so OCR has something to read.

### Audio

ColPali does not embed a waveform, and 0.0.2 does not add an audio-vector collection. Speech joins the text arm that already exists.

ffmpeg extracts a 16 kHz mono WAV beside the frames. A rootless CPU container, `whisper`, runs faster-whisper `base.en` in int8. The package pins are in `services/whisper/Containerfile`. It listens on the bridge and on `127.0.0.1:8090`. It does not take the GPU. Granite shares the card with ColPali; Whisper does not. Ingest posts the WAV and gets segments of `{start_ms, end_ms, text}`.

Each segment is attached to the sample whose one-second window contains the segment midpoint. The chunk text is the OCR lines, then the transcript lines. Granite embeds that combined string when it is non-empty. The chunk id stays `document:page:ordinal` with the sample index as `page`, and `timestamp_ms` stays on the Qdrant point. Fusion can then cite one hit for the picture and the speech.

A clip with no audio track skips the whisper call and logs `audio=none`. That is a success for a silent file. A whisper failure on a file that has an audio track fails the ingest. It is not rewritten as a timestamp.

### Fixture and check

Add `benchmarks/fixtures/lab-clip.mp4`, about three seconds, H.264, one distinct picture per second, built by the pinned ffmpeg from three JPEGs so the expected sample count is 3. Each JPEG has a short phrase drawn on it, a different phrase per second. `benchmarks/fixtures/lab-clip-audio.wav` is committed beside it and muxed into the MP4. The words that name the second picture are spoken during the second second. Questions live in `benchmarks/fixtures/media-questions.jsonl` and are not appended to `questions.jsonl`. One question asks for the words on sample 2. One question asks for the words spoken over sample 2.

One ingest command:

```bash
bash build-injector.sh ingest /fixtures/lab-clip.mp4
```

The gate line is `INGEST COMPLETE` with `pages=3` and `embedded=3` on the first run, and `skipped=3` on the second. `bench` with `QUESTIONS=/fixtures/media-questions.jsonl` ranks `lab-clip.mp4` sample 2 first on the visual list for the on-frame question, and first on the text list or the dense list for the spoken question. Re-ingest of `lab-clip.mjpeg` still skips, proving the JPEG path survived the ffmpeg change. The media scores are printed in their own README block. That block has no Docs2DB column. Docs2DB does not ingest this clip.

### Steps

1. Add the pinned ffmpeg stage and confirm `ffmpeg -version` inside the injector image.
2. Draw the three labeled JPEGs, mux `lab-clip-audio.wav`, and write `lab-clip.mp4`. Check the file is H.264 and not a renamed JPEG sequence.
3. Extend ingest for `.mp4`, `.m4v`, `.png`, and `.jpg`. Leave the MJPEG branch in place.
4. Store `timestamp_ms` on the Qdrant payload. Send each JPEG to Docling. Extract the WAV and post it to whisper. Merge OCR and the overlapping transcript into the chunk. Skip Granite when that text is empty.
5. Ingest the MP4 twice. Then run the two media questions.
6. Confirm `lab-notes.pdf` ingest still skips images and the lab-notes bench is unchanged.

### Gates

- `ffmpeg -version` in the injector image prints the pinned build.
- `curl -fsS http://127.0.0.1:8090/health` returns whisper ready on CPU.
- First MP4 ingest embeds 3 frames. Second ingest skips 3. The chunk for sample 2 contains the phrase drawn on that frame and the phrase spoken over it.
- Visual rank for the on-frame question is sample 2. Text or dense rank for the spoken question is sample 2.
- `lab-clip.mjpeg` still ingests through the Go splitter.
- `benchmarks/results/docs2db.jsonl` is not rewritten by this plan.
- The README media block says sampled H.264, Docling OCR, and a CPU transcript. It has no Docs2DB column and no claim about photos that contain no writing.

### Risks

The static ffmpeg binary is digest-pinned, and `docs/LAB.md` records the version. Whisper is the faster-whisper package in its image, not a second pinned binary. If the ffmpeg copy fails, 0.0.2 still ships the MJPEG path and the README says H.264 did not land. Do not add RPM Fusion to get past that. If whisper fails its health check, the release does not pretend the spoken question passed. Eight frames times a ColPali page embed is several seconds. The cap is what keeps a long file from occupying the GPU. `base.en` on a three-second clip is a CPU cost, not a GPU cost. A long recording still goes through the 8-frame cap, and the transcript is kept only for those eight seconds.

### Out of scope

An audio embedding model and a second vector collection, a vision-language caption model, speaker diarization, shot detection, a learned frame picker, and a Docs2DB run on this clip. Docs2DB does not ingest it. The README media block is the comparison surface for these questions.

## 0.0.2 cut

Ship the tag when every row below is true. The 0.0.1 table stays in the README above the new one.

| Order | Plan | Finished when |
| --- | --- | --- |
| 1 | Plan 3 | `deploy/granite/up.sh` and the README name one device, GPU or CPU, and the lab-notes ranks are unchanged |
| 2 | Plan 2 | Docling chunks replace page blobs, images still skip, and the lab-notes bench still ranks the labeled pages |
| 3 | Plan 5 | `lab-clip.mp4` embeds 3 frames and skips them on the second run. Sample 2 ranks first visually for the on-frame question and on text or dense for the spoken question. MJPEG still works |
| 4 | Plan 4 | User services for the API, gateway, Qdrant, Postgres, Granite, Docling, and whisper restart clean. The injector stays manual |
| 5 | Plan 1 | PDF hit files for the injector and for Docs2DB both exist. The new table sits beside the 0.0.1 wiring check and names the Granite device |

The release notes list those five gates, the Granite device, and the media path (sampled H.264, Docling OCR, CPU transcript, no audio embedding, no caption model). They do not say the injector beat Docs2DB. Kubernetes manifests are updated as files and are not applied. The tag is cut only after this list is true.
