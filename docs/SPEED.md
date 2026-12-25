# Making ingest faster

Querying is already quick. On the 30-page corpus, a visual query was about 50 ms at the median. Ingest is the slow part. Stage A of Open RAG Bench landed at about 0.1 to 0.3 embedded pages per second, with ColPali, Docling, and Granite one after another. The 0.0.3-B sweep used `ingest-dir`, which overlaps Docling on one paper with ColPali on the next. That resume embedded 11,193 pages at 0.124 pages per second. One 10-page paper produced 736 text chunks and took 110 seconds. This note is the explanation of that pace, and the order of the remaining changes. Batching and the text-layer path are not in the running ingest.

The card is an RTX 3060 Laptop with 6 GiB. ColPali's weights use about 2.2 GiB. Granite sits beside them. Together that is about 3 GiB. The other 3 GiB stays free.

## Where the time goes

Every paper walks the same four steps.

1. Poppler renders each page. That part is cheap.
2. ColPali embeds those pages one at a time and writes each multivector to Qdrant. The service holds a GPU lock and returns a single image. A batch of pages never happens, so the free 3 GiB is never asked for.
3. Docling then parses the whole PDF on the CPU, in one call. The client waits 15 minutes, and the ingest context is 90 minutes. A paper that exceeds that wait fails after its pages are already in Qdrant.
4. Granite embeds the chunks one HTTP call at a time. It shares the GPU, and it does not start until Docling has returned. A paper with hundreds of chunks pays that round trip hundreds of times.

The one-file `ingest` command still walks one PDF at a time. It does not start the next page until Qdrant has the current one, and it does not start Granite until Docling returns. `ingest-dir` keeps two papers open: Docling on paper N while ColPali embeds paper N+1. Granite still waits for that Docling call, and it does not run beside ColPali.

Disk is not the wait. A page image and a 1030-by-128 multivector are small next to a multi-second model call. More memory on this card, or more memory in the machine, does not make a single GPU call faster. A second ColPali process does not fit beside the one that is already resident.

## What to change, in the order it pays off

**Overlap the two devices.** Run Docling on one paper while ColPali embeds the next. The CPU and the GPU are both busy, and the 6 GiB card stays as it is. `ingest-dir` is that overlap. It is the ingest for 0.0.3-B.

**Batch ColPali, then Granite.** Two to four pages in one forward pass is what the free 3 GiB is for. The same idea on Granite turns hundreds of chunk calls into a few. A bigger GPU helps here, because the batch can grow. It does nothing for a batch of one.

**Skip OCR when the PDF already has a text layer.** arXiv papers are in that set. Docling's layout and OCR path is why a paper can spend the whole client wait and still fail. A text-layer fast path shortens the common case. Putting Docling on this same GPU fights ColPali for the card. A second GPU is the point where Docling-on-GPU and a second ColPali worker both become real. Until then, one ColPali process stays the rule.

**Keep a failed text pass from dropping the pages.** A Docling timeout fails the file today. The pages are already in Qdrant. A retry should redo the chunks only.

A second ColPali on this 3060 is not in the plan. The weights alone are about 2.2 GiB, and Granite already shares the card. A second GPU is how the injector becomes a queue of workers. On this machine, the speed is overlap and batching.

## When

The overlap of Docling on paper N with ColPali on paper N+1 is the ingest for 0.0.3-B, in [PLANS.md](../PLANS.md). Batching and the text-layer path stay later. The 0.0.4 cut is still the drop folder, the live index, and the search tool.
