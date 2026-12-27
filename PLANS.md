# Next plans

0.0.2 is tagged. The five plans below, through the 0.0.2 cut, are the record of that release. 0.0.3 is tagged on Stage A. 0.0.3-B is the full Open RAG set. 0.0.4 is the live folder.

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

## 0.0.3 and 0.0.4

0.0.3 is a measurement release. It runs this injector beside Granite-on-GPU and beside Docs2DB on the public Open RAG Bench set and publishes the table. 0.0.4 is the larger release: a folder you drop rich media into, searchable while the ingest is still going, with Granite embedding the new words and ColPali embedding the new frames. 0.0.4 waits until the 0.0.3-B full set has been scored. One ColPali process cannot ingest a benchmark and watch a folder at the same time.

```mermaid
flowchart LR
  bench["0.0.3\nOpen RAG Bench table"]
  watch["0.0.4\nDrop folder"]
  live["0.0.4\nQuery during ingest"]
  mcp["0.0.4\nLocal search tool"]
  bench --> watch
  watch --> live
  live --> mcp
```

Shared rules from 0.0.2 still hold. Rootless Podman. One ColPali process, with Granite sharing that card. Docling and Whisper stay on CPU. Docs2DB keeps the CPU torch wheel in its own virtualenv. Fusion stays reciprocal rank fusion, k=60. The lab-notes 1.000 table and the corpus-v1 table stay where they are. Video still stays out of any Docs2DB hit file.

## 0.0.3. Open RAG Bench, side by side

### Outcome

A third results table. Same PDFs and same questions through the injector and through Docs2DB. The injector columns are visual, text, dense, and fused. Dense is Granite 30M on the GPU. The Docs2DB column is that project's own chunker, Granite 30M, pgvector, and rerank, on CPU. The caption names both devices. The table is split by how the question was written: text, text plus a figure, text plus a table, and text plus both. Recall@5, MRR, and nDCG@5 are reported twice: once for the paper, and once for the page. Query latency p50 and p95 are printed for the injector. Docs2DB ingest time is its own line.

### What the corpus actually is

The note that pointed here said 1,000 questions. The published set is larger than that, and the labels are not pages.

[vectara/open-rag-bench](https://github.com/vectara/open-rag-bench) is the generator. The files we score are the Hugging Face dataset [vectara/open_ragbench](https://huggingface.co/datasets/vectara/open_ragbench): 1,000 arXiv PDFs (400 are the golden paper for at least one question, 600 are hard negatives), and 3,045 questions. Of those questions, 1,914 are text, 763 need a figure, 148 need a table, and 220 need both. `qrels.json` marks one paper id and one section index. It does not mark a PDF page. `pdf_urls.json` is how the PDFs are fetched. The corpus JSON already holds extracted text, markdown tables, and base64 images. We ingest the PDFs themselves, because ColPali reads pixels and Docs2DB ingests PDFs. The JSON is the label source.

Pin the Hugging Face revision in `benchmarks/fixtures/open-rag/PIN`. The downloaded PDFs and the dataset cache stay out of git. The question file, the paper list, and the section-to-page crosswalk are committed.

### Two scores, because a section is not a page

Document score: a hit counts when the paper id matches. Pages inside that paper collapse to one document, highest score kept. This score does not need a page map, and it is the score that uses the hard negatives. A run that omits the hard negatives makes this number easier, so the table names how many hard negatives were in the index.

Page score: after ingest, align each labeled section to pages by overlap with that page's Docling text. A page is relevant when the overlap clears a fixed threshold written in the crosswalk file. A question whose section never clears the threshold stays in the document score and drops out of the page score. The page table prints how many questions were dropped. Five papers are checked by hand before the threshold is frozen. A section index is never treated as a page number.

`benchmarks/score` keeps the `{document, page}` metrics used for lab-notes and corpus-v1. The Open RAG adapter is a separate command. It does not rewrite those two hit files.

### Slice, then the rest

Stage A is the release gate. Forty golden papers, chosen so each of the four question sources appears, every question that cites those papers, and forty hard-negative papers. Ingest that set with the injector. Replay lab-notes and require 1.000 again. Bench it. Run Docs2DB on the same PDFs, still on its private database, still refusing ports 5432, 6333, and 8000. Score both hit files. That pair of files is enough to publish the table, labeled Stage A.

Stage B adds the remaining golden papers and the remaining hard negatives. If both Stage B hit files exist before the tag, the README table is Stage B and says so. If they do not, the README table stays Stage A and says the rest was not in the index. A thousand papers at the 0.0.2 embed rate is an overnight run on this 6 GiB card. The tag does not wait on an unfinished overnight run, and it does not describe a slice as the full benchmark.

### Steps

1. Record the dataset revision. Convert `queries.json` and `qrels.json` into a question file that keeps `type` and `source`.
2. Download the Stage A PDFs from `pdf_urls.json`.
3. Ingest them. Build the crosswalk. Hand-check five papers. Freeze the overlap threshold.
4. Replay the lab-notes bench. Then bench Stage A to `benchmarks/results/open-rag-injector.jsonl`.
5. Run Docs2DB on the same directory to `benchmarks/results/open-rag-docs2db.jsonl` and score it with the same adapter.
6. If the card and the disk still have room, repeat for Stage B.
7. Put the table in the README only after both hit files for that stage exist.

### Gates

- Lab-notes replay is still 1.000 on visual, text, dense, and fused.
- corpus-v1 hit files are unchanged.
- Every published question has a paper id that was ingested.
- The page table states how many questions the crosswalk dropped.
- The README names the stage, the Granite device on each side, and the four sources. It has no sentence that says one system retrieves better.
- Docs2DB's virtualenv is still the CPU wheel.

### Risks

Section text can sit on a different page from the figure it describes. Those questions fall out of the page score and remain in the document score. That is the honest split: the figure questions are where ColPali has a chance to name a page the text arms miss, and the text questions are where Granite and Docs2DB are the fair comparison. Docs2DB on Stage B holds the CPU for a long time. Qdrant will grow by about half a megabyte of multivector per page. Watch the disk before Stage B.

### Out of scope

Generating an answer from `answers.json`. Submitting to Open RAG Eval. Query rewriting, a learned fusion weight, and moving the Docs2DB embed onto the GPU. Video and audio. A folder watcher. MCP.

## 0.0.4. A folder that updates the index while you ask

0.0.3-B is tagged. The full Open RAG table stays the published measurement. 0.0.4 is the live index: a folder you drop rich media into, searchable while ingest is still going, with a `search` tool a client loads beside the unmodified RHEL MCP server.

### Outcome

Drop a PDF, a still, or a video into a directory on this VM. The injector picks it up and indexes it without a person running `build-injector.sh`. A question asked while that ingest is still running sees the pages and the frames that have already landed. Granite embeds each new OCR line and each new transcript line as they are written. ColPali embeds each new page and each new frame. The model weights do not change. A local search tool, on the gateway that already listens at `127.0.0.1:8000`, returns the ranked hits with the chunk text and, for a frame, the timestamp. A caller that never sees the pixels still gets the words Granite ranked.

The last piece is a simple page on loopback. A person drops a file onto it and types a question. The page writes the file into the same inbox the watcher already reads, and it asks the same `search` the gateway already serves. The inbox, the live upsert, and the search tool land first. The page is the window a person uses after those three work.

This is the shape from the 0.0.2 notes. Rich media, including a training video you do not have time to watch, becomes searchable as it arrives. Granite is the text arm of that index, which is the part that makes the company model carry the new words. The visual arm stays ColPali. Docs2DB is not asked to ingest the video.

### Starting point

0.0.3-B left a full Open RAG index in Qdrant and Postgres, `ingest-dir` with the N and N+1 cadence, a manifest that remembers pages before the text pass finishes, and a Granite split at 8192 characters. One-file `ingest` still takes a single path. An MP4 is one frame a second, at most eight frames, then Docling and a CPU transcript, joined onto those frames. A second ingest of an unchanged file skips. The gateway is a proxy to ColPali. It does not search Qdrant or Postgres. There is no MCP server and no directory watch. The 8-frame cap was a GPU budget for a three-second clip. A twenty-minute video under that cap is eight seconds of picture.

The Open RAG index stays in collection `pages` and database `colpali`. The 0.0.4 lab index is collection `live` and database `colpali_live`. The 0.0.3-B hit files stay on disk either way. Lab-notes 1.000 is a score against a small labeled set, so the 0.0.4 demo does not ask those three questions against the 1,000-paper index. There is no page yet for a person to drop a file or type a question.

### What 0.0.3-B already settled

The watcher reuses the 0.0.3-B ingest rules. Page hashes flush when the Qdrant upsert succeeds. A file is complete when Granite finishes and the text mark is written. A Docling failure leaves the pages in Qdrant. A Granite chunk longer than 8192 characters is split before it is stored. A directory of PDFs keeps the N and N+1 overlap. Granite and ColPali still take turns on the one GPU. The Docling client still waits 15 minutes, and a file over 40 MiB still fails the text pass. The watcher is a user service, the same survival rule as the Stage B sweep.

Batching ColPali, skipping OCR on a text layer, and a second ColPali process stay later. The overlap is already in the running ingest.

### Decisions to freeze before the code

The frame budget becomes one frame every ten seconds, at most 32 frames, for a file longer than eight seconds. A file of eight seconds or less still samples one frame a second, at most eight frames. The three-second lab clip still embeds its three frames. The transcript is extracted for the whole file and attached only to samples whose window contains the phrase. On a long file that window is ten seconds. Thirty-two frames is the GPU budget for one video on this card. A longer file is a coarser scan, and the README says so.

The first frames are upserted before the later frames exist. A query during ingest reads whatever is already in Qdrant and Postgres. It does not wait for the file to finish. When the file finishes, the manifest is written and a second pass skips completed frames.

The 0.0.4 lab index is a second Qdrant collection and a second Postgres database. The Open RAG collection `pages` and database `colpali` stay in place. Search, the watcher, and the lab-notes replay for this release use the live lab stores. The published Open RAG tables are not rescored.

The config line is a path. Anything on that path is indexed. The watcher follows create, update, and delete. Create and update ingest. Delete removes that document's Qdrant points and Postgres chunks. The first path on this VM is `$HOME/.local/share/colpali-injector/inbox`. Files move to a `done` directory after the manifest is written. A file that fails moves to `failed` with the ingest log line beside it. The watcher is a user service. It is not a dnf package and it is not a cluster. Inference stays on this machine, using the ColPali, Granite, Docling, and Whisper caches already on disk. A query does not call a hosted model. That is the air-gapped shape: the files and the index do not leave the box.

### Callable MCP

The MCP server for RHEL (`linux-mcp-server`, the GA server in the RHEL extensions repository) is a diagnostics server. Its tools read logs, services, and Performance Co-Pilot. It has no slot where we register a retrieval index, and we do not patch that binary.

What Goose, Claude Code, and the same client that already loads the RHEL server can do is load a second MCP server. 0.0.4 adds that server, `colpali-mcp`. One tool, `search`. Arguments are the question and a limit. Each row is document, page, timestamp when the hit has one, snippet, score, and mode. The list is the fused list. The snippet is the chunk text Granite ranked, so a caller that never sees pixels still gets the words. The tool does not generate a paragraph.

Two transports, one implementation. stdio, so a client config can name the command the way it names `linux-mcp-server`. Loopback HTTP on the gateway that already listens at `127.0.0.1:8000`, so a client that only accepts a URL can point at this machine. A question through either transport returns the same top hit as `bench` on the three lab-notes questions. Granite is the embedding model inside that search. The README shows a Goose snippet with both servers and says the RHEL server is not modified.

### A page to drop and ask

The inbox is a directory. A person who is not running a shell still needs a place to put a file and a place to type a question. 0.0.4 ends with one loopback page for that. The drop zone follows the surfing page in `dasmlab_home`: drag a file onto the box, or click to browse. The upload writes the bytes into `$HOME/.local/share/colpali-injector/inbox`. The watcher already treats that directory as the index. The question box posts to the gateway `search` and prints the ranked rows: document, page, timestamp when the hit has one, snippet, score, and mode.

The page listens on `127.0.0.1`. It does not embed, and it does not talk to Qdrant or Postgres on its own. The same two calls, drop into the inbox and search on the gateway, are the shape that later sits in front of a Kubernetes service. This release does not apply those manifests. The page is last because it is the window on work that already has to be true: a dropped file ingests, a query during ingest sees frames that have landed, and search returns the lab-notes hits.

### What we measure

One video of a few minutes, with a sentence spoken at a known moment and the same words drawn on that frame. Ask that question before the watcher sees the file, again after the first frames are in, and again when ingest completes. The table has three rows (before, during, after) and the four injector lists. The during row is the release gate: the spoken moment is already rank 1 on dense or on visual before the process exits. Granite's column moving from a miss to a hit is the demonstration that the new words landed in the company embedder. ColPali's column is the picture. Fused is both.

The lab-notes bench is replayed after the watcher has run, and it is still 1.000. Docs2DB is not in this table.

### What we want to learn

- Whether a query during ingest returns a page or frame that has already landed, and how long that first hit takes while ColPali is still embedding.
- Whether the visual list can name the spoken moment before Whisper returns, and whether the Granite list moves from a miss to a hit once the transcript is attached.
- How the one ColPali process behaves when the watcher and a search both need the GPU. The watcher waits its turn.
- Whether the 32-frame budget is enough to find a known moment in a clip of a few minutes, and what a coarser scan misses.
- How inbox create, update, delete, partial files, and Docling failures behave on a live folder, including the 40 MiB Docling limit and the 15-minute Docling wait.
- Search latency on the live lab index. The Open RAG fused p50 of about 12 seconds stays the published full-set number.
- Whether stdio `search`, gateway `search`, and `bench` name the same top hit on the three lab-notes questions.
- Whether a person can drop a file on the loopback page and ask a question without a shell, and whether that page still only writes the inbox and calls gateway `search`.

### Steps

1. Freeze the 32-frame budget in `internal/render/ffmpeg.go`. Re-ingest `lab-clip.mp4` and confirm it still embeds 3 and skips 3.
2. Create the live lab collection and database. Leave the Open RAG stores in place. Ingest lab-notes into the live stores and require 1.000.
3. Add the inbox watcher. Drop `lab-notes.pdf` in and confirm the manifest matches a manual ingest.
4. Upsert each frame as it is embedded, and write the manifest at the end.
5. Add `search` on stdio and on the gateway. A question through either one returns the same top hit as `bench` for the three lab-notes questions. Write the Goose snippet that loads `linux-mcp-server` and `colpali-mcp` side by side.
6. Run the before, during, and after questions on the longer clip. Publish that small table.
7. Replay lab-notes.
8. Add the loopback page. Drop a PDF on it, wait until the watcher finishes, and ask one lab-notes question. The page is last. It does not start until the inbox, the live upsert, and search already work.

### Gates

- `lab-clip.mp4` still embeds 3 frames under the new budget.
- The Open RAG collection and the 0.0.3-B hit files are unchanged.
- A PDF dropped in the inbox reaches `INGEST COMPLETE` without a manual command.
- The during-query hits the labeled moment on dense or on visual.
- The MCP row and the gateway row for that question name the same document and page.
- Lab-notes is still 1.000 on the live lab index.
- The README says the weights are unchanged, names the 32-frame budget, and keeps video out of the Docs2DB table.
- A PDF dropped on the loopback page reaches the inbox, the watcher ingests it, and a question typed on that page returns a hit from gateway `search`.

### Risks

A watcher and a bench that both embed will serialize on the one ColPali process. The watcher waits its turn. It does not start a second worker. A video with no speech and no writing still has frames in Qdrant and an empty Granite chunk. The during row will show a visual hit and an empty text arm, and the writeup says that. Whisper on a long file is a CPU cost after the frames are chosen. The transcript can arrive later than the frames. The during row is allowed to be visual-only if the transcript has not returned yet, and the after row is where the Granite column must move. Mixing the live lab questions into the Open RAG collection would change lab-notes ranks, which is why the live stores are separate.

### Faster ingest

[docs/SPEED.md](docs/SPEED.md) is the writeup. Stage A landed at about 0.1 to 0.3 pages per second. The 0.0.3-B resume with `ingest-dir` embedded 11,193 pages at 0.124 pages per second. The remaining later work is batching ColPali and then Granite, skipping OCR when the PDF already has a text layer, and retrying chunks without dropping pages that are already in Qdrant. A second ColPali process stays off this card. A second GPU is the point where Docling-on-GPU and a second worker both fit.

### Out of scope

Changing Granite's weights, a training loop, and any description of this as self-training. A caption model for frames with no writing. An audio-vector collection. A multi-user service, a dnf install, and applying the Kubernetes manifests. The loopback page is the first drop-and-ask window on this VM. The cluster service is later. Docs2DB on the video. Raising the frame budget past 32 on this card. A second ColPali process on this 6 GiB card. Rescoring Open RAG. Batching pages into one ColPali call. Skipping OCR on a text layer.

## 0.0.3 cut

| Order | Piece | Finished when |
| --- | --- | --- |
| 1 | Pin and adapter | The question file keeps `source` and `type`, and the dataset revision is in `PIN` |
| 2 | Stage A ingest | The forty golden papers and forty hard negatives are in Qdrant and Postgres, and lab-notes is still 1.000 |
| 3 | Crosswalk | Five papers match by hand, and the page table counts the questions it dropped |
| 4 | Both hit files | Injector and Docs2DB are scored with the same adapter |
| 5 | README | The table names the stage, the four sources, and both Granite devices |

0.0.3 is tagged on Stage A. The rest of the set is [0.0.3-B](#003-b-the-rest-of-open-rag-bench). It was not required to cut this tag.

## 0.0.3-B. The rest of Open RAG Bench

0.0.3-B is the same measurement on all 1,000 papers, ingested with the N and N+1 cadence below. It is a follow-up to the 0.0.3 tag, not a rename of 0.0.4. The drop folder, the live index, and the search tool stay on 0.0.4. One ColPali process still cannot ingest a benchmark and watch a folder at the same time.

### Outcome

A full-set table replaces the Stage A table in the README once both new hit files exist. The Stage A files stay where they are, and the 0.0.3 tag stays on the Stage A commit. Until both full hit files exist, the published table remains Stage A. The README also prints the overlapped ingest rate beside the Stage A serial rate.

### Why the Stage A numbers are not reused

The Stage A index holds 80 papers. The full index holds 400 golden papers and 600 hard negatives. Every new paper can change a rank, so the full score is a new bench of all 3,045 questions. It is not the Stage A rows plus a second slice. Document score still collapses pages of one paper to the highest score. Page score still uses the frozen crosswalk threshold. A question with no page stays in the document score, and the page table prints the new drop count.

### The N and N+1 cadence

Today `ingest` takes one PDF. Poppler renders it, ColPali embeds each page and Qdrant stores it, Docling chunks the whole PDF on CPU, then Granite embeds those chunks on the GPU, then the manifest is written. The shell starts the next PDF only after that process exits. During Docling the GPU sits idle. During ColPali and Granite the CPU Docling service sits idle.

The cadence keeps two papers open, and one caller on the GPU.

1. Paper N finishes its page embeds. The page hashes are flushed to the manifest. Docling starts on N. That call does not take the GPU.
2. The GPU embeds the pages of paper N+1 while that Docling call is in flight. The log line is `overlap colpali=<N+1> docling=<N>`.
3. When the pages of N+1 are stored, Docling starts on N+1. The GPU is then free for Granite on N, once Docling of N has returned. If Docling of N is still running, the GPU waits for it and then embeds those chunks. Granite and ColPali do not run in the same moment.
4. Paper N+2 does not start until paper N's chunks are stored and its text mark is in the manifest. Two papers are in flight. A third is not.

The first paper pays its ColPali time before any overlap. The last paper has no partner, so its Docling runs with the GPU idle, the same as today. Across the middle of the queue, the GPU work of a paper (ColPali pages, then later its Granite chunks) and the Docling work of its neighbor run in the same stretch. The shorter of those two is covered by the longer one. This plan does not name a speedup factor. Stage A landed at 0.1 to 0.3 pages per second because the three steps were added end to end. The sweep prints the overlapped pages per second next to that.

`ingest` stays the one-file command, for lab-notes and for a single path. The queue is a new `ingest-dir` command in the same process. A shell that runs one container per PDF cannot overlap, because the container exits before the next PDF starts. The injector image is built from `deploy/Containerfile`. It is not rebuilt while a sweep is running.

The manifest gains a text mark. Page hashes flush when the Qdrant upsert succeeds, so a crash keeps those pages. The paper is complete when Granite finishes. A retry of a paper that has page hashes and no text mark skips ColPali and reruns Docling and Granite. Chunks for that document are still replaced. A Docling failure leaves the pages in Qdrant, records the paper on the retry list, and lets N+1 keep the pages it has already stored.

### A chunk longer than Granite accepts

Granite's `/v1/embed` field takes at most 8192 characters (`services/granite/app.py`). The model then keeps the first 512 tokens of that string. On 2026-12-18 the sweep stopped on `2410.01999v4.pdf` chunk `27:14`: Granite returned 422 `string_too_long`, the text mark was never written, and the pages for that paper and the next one were already in Qdrant. 455 papers already had a text mark.

`ingest` and `ingest-dir` now split a Docling chunk on whitespace into pieces of at most 8192 characters before those rows are stored. A chunk with no space inside that window is cut on the character limit. Each piece keeps the page, gets its own chunk id, and is embedded on its own. The log line is `chunk split document=... page=... characters=... parts=...`. The words stay in Postgres. A Granite or Qdrant error that is not this length limit still stops the sweep.

A resume skips a paper whose page hashes and text mark match. A paper with pages and no text mark skips ColPali and reruns Docling and Granite. The 455 finished papers stay. The image is rebuilt for this split only while the sweep is stopped, from `deploy/Containerfile`, and the same user unit continues.

### Scale on this machine

Stage A was 80 papers and 2,235 pages. The remaining 920 papers are on the order of 25,000 more pages. At the serial rate that is on the order of a day and a half of injector time, and the cadence shortens it by covering the smaller of the GPU work and Docling. Docs2DB embedded the 80 papers on CPU in 4,086 seconds, so its remaining embed is on the order of half a day after those PDFs are converted. The cadence does not speed Docs2DB. The PDFs live on the 300 GB disk. The home volume still holds the index, with about 53 GB free when 0.0.3 was tagged, and the extra multivectors are on the order of 13 GB.

Docs2DB stays on the CPU wheel, in its private database, off ports 5432, 6333, and 8000. It starts after the injector sweep, so its conversion and the injector's Docling call do not share the CPU. The run is a user service, so a dropped local connection does not stop it. A resumed run keeps `source.json` files that already exist and deletes only an empty paper directory that has none. The injector sweep is a user service for the same reason.

### Docs2DB ingest finished and then did not exit

On 2026-12-22 at 22:34:59 the full Docs2DB run printed `1000 files ingested in 93247.38 seconds`. All 1,000 paper directories then held `source.json`. The ingest parent and one leftover worker stayed in `futex_do_wait` with no CPU after that line. `benchmarks/docs2db/run.sh` waits for ingest before it relabels, chunks, embeds, loads, and asks questions, so those steps never started. The 80 Stage A `chunks.json` files stayed in place. The full hit file is written only at the query step.

Stopping that hung ingest makes `run.sh` exit, and the script's cleanup removes the private database. The conversions stay in `docs2db_content`. A resume sets `DOCS2DB_RESUME=1`, keeps those `source.json` files, and points `DOCS2DB_RESULTS` at `benchmarks/results/open-rag-full-docs2db.jsonl`. Ingest skips a paper whose stored source hash still matches. The Stage A hit file `open-rag-docs2db.jsonl` stays where it is. Scoring waits until the full Docs2DB hit file exists.

The resume on 2026-12-24 skipped all 1,000 stored papers, relabeled 5,145 body lines, chunked 1,000 files, embedded them on CPU, and wrote `benchmarks/results/open-rag-full-docs2db.jsonl` with 3,045 questions. Both full hit files were then scored with the same adapter. The full-set table is in the README. The `0.0.3-b` tag is this full-set commit. The `0.0.3` tag stays on the Stage A commit.

### Steps

1. Add `ingest-dir` with the cadence above. Replay lab-notes through the one-file command and require 1.000 on visual, text, dense, and fused. A second run skips 3.
2. Download the remaining PDFs from the pinned `pdf_urls.json`. They stay gitignored. The download place is the 300 GB disk labeled `open-rag`, mounted at `/mnt/open-rag`. `benchmarks/fixtures/open-rag/pdfs` is a bind mount of `/mnt/open-rag/pdfs`, so the existing path is that disk. The 80 Stage A PDFs are already there, and about 294 GB is free.
3. Prove the cadence on the first two new PDFs. The overlap line appears, both print `INGEST COMPLETE`, and Qdrant grows by those pages only. If the overlap line does not appear, stop.
4. Ingest the rest of the 920 with that same process into the existing Qdrant and Postgres. Leave the 80 in place. Leave lab-notes and corpus-v1 out of this index.
5. Extend `crosswalk.jsonl` with the same threshold. Do not refit it. Print how many of the 3,045 questions have no page.
6. Bench all 3,045 questions to `benchmarks/results/open-rag-full-injector.jsonl`. Leave `open-rag-injector.jsonl` as the Stage A record.
7. Run Docs2DB on the new PDFs with the Stage A conversions kept. Write `benchmarks/results/open-rag-full-docs2db.jsonl`. Leave `open-rag-docs2db.jsonl` as the Stage A record.
8. Score both full hit files with the same adapter, document and page, split by the four sources. Put that table in the README only after both files exist, and label it as the full set. Print the overlapped pages per second beside the Stage A rate. Tag `0.0.3-b` on that commit. Do not move the `0.0.3` tag.

### Gates

- Lab-notes replay is still 1.000, and the second run skips 3.
- The first pair logs `overlap colpali=... docling=...` before the remaining papers start.
- The Stage A hit files and the `0.0.3` tag are unchanged.
- The full index is the 1,000 papers.
- corpus-v1 hit files are unchanged.
- The page table states how many questions the crosswalk dropped.
- The README names the full set, the four sources, both Granite devices, and the overlapped ingest rate.
- Docs2DB's virtualenv is still the CPU wheel.
- The notes do not say one system retrieves better.

### Out of scope

0.0.4. A second ColPali process. Batching pages into one ColPali call. Skipping OCR on a text layer. Moving the Docs2DB embed onto the GPU. Running Docs2DB beside the injector sweep. Query rewriting, a learned fusion weight, and submitting to Open RAG Eval.

## 0.0.4 cut

| Order | Piece | Finished when |
| --- | --- | --- |
| 1 | Frame budget | The lab clip still embeds 3. A longer file stops at 32 frames |
| 2 | Live lab stores | Lab-notes is 1.000 on the second collection and database. The Open RAG stores stay |
| 3 | Inbox | A dropped PDF ingests with no manual command |
| 4 | Live upsert | A query during ingest sees frames that have landed |
| 5 | Search tool | stdio and gateway search return the same top hit on lab-notes, beside an unmodified RHEL MCP server |
| 6 | During row | The spoken moment is rank 1 on dense or visual before ingest exits |
| 7 | Drop page | A PDF dropped on the loopback page is ingested, and a typed question returns a gateway hit |

The 0.0.4 notes say the index updates while the file is ingested and the weights do not. They do not say the injector beat Docs2DB.
