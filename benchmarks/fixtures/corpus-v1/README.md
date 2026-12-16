# corpus-v1

Synthetic pages drawn for this repo. The labels are in `generate.py`, next to the sentences and figures they describe. `lab-notes.pdf` is not part of this average.

Six PDFs, five pages each. `backup-window.pdf`, `gpu-quota.pdf`, and `patch-cadence.pdf` are prose. `rack-chart.pdf`, `cable-map.pdf`, and `badge-slide.pdf` are figures. Twenty questions are in `questions.jsonl`. One question names two backup pages. Eight questions ask about a mark on a figure: a tall bar, a large slice, a red row, a red link, a star, a dashed path, an outline, or a green badge.

Regenerate with `python3 generate.py` after `pip install reportlab`. The committed PDFs are the run that was scored.
