#!/usr/bin/env python3
"""Synthetic corpus. Labels live next to the pages they describe."""

import json
from pathlib import Path

from reportlab.lib.colors import Color, black, white
from reportlab.lib.pagesizes import letter
from reportlab.pdfgen import canvas

OUT = Path(__file__).resolve().parent
RED = Color(0.75, 0.1, 0.1)
GREEN = Color(0.1, 0.55, 0.2)
BLUE = Color(0.15, 0.25, 0.7)
GRAY = Color(0.75, 0.75, 0.75)
ORANGE = Color(0.85, 0.45, 0.1)


def wrap(text, width=88):
    words = text.split()
    lines, line = [], ""
    for word in words:
        trial = word if not line else f"{line} {word}"
        if len(trial) > width:
            lines.append(line)
            line = word
        else:
            line = trial
    if line:
        lines.append(line)
    return lines


def prose(name, pages):
    pdf = canvas.Canvas(str(OUT / name), pagesize=letter)
    for title, body in pages:
        pdf.setFillColor(black)
        pdf.setFont("Times-Roman", 16)
        pdf.drawString(72, 740, title)
        pdf.setFont("Times-Roman", 12)
        y = 700
        for paragraph in body:
            for line in wrap(paragraph):
                pdf.drawString(72, y, line)
                y -= 16
            y -= 8
        pdf.showPage()
    pdf.save()


def start(name):
    return canvas.Canvas(str(OUT / name), pagesize=letter)


def caption(pdf, text):
    pdf.setFillColor(black)
    pdf.setFont("Times-Roman", 16)
    pdf.drawString(72, 740, text)


def finish(pdf):
    pdf.save()


def rack_chart():
    pdf = start("rack-chart.pdf")
    caption(pdf, "Capacity by quarter")
    heights = [90, 130, 240, 110]
    labels = ["Q1", "Q2", "Q3", "Q4"]
    for index, height in enumerate(heights):
        pdf.setFillColor(BLUE if index == 2 else GRAY)
        pdf.rect(90 + index * 110, 180, 70, height, fill=1, stroke=0)
        pdf.setFillColor(black)
        pdf.setFont("Times-Roman", 12)
        pdf.drawString(108 + index * 110, 160, labels[index])
    pdf.showPage()

    caption(pdf, "Traffic share")
    slices = [(ORANGE, 40), (BLUE, 220), (GRAY, 70)]
    names = ["amber", "blue", "gray"]
    x = 80
    for color, width in slices:
        pdf.setFillColor(color)
        pdf.rect(x, 360, width, 80, fill=1, stroke=0)
        x += width + 16
    pdf.setFillColor(black)
    pdf.setFont("Times-Roman", 12)
    pdf.drawString(80, 320, "amber")
    pdf.drawString(160, 320, "blue")
    pdf.drawString(280, 320, "gray")
    pdf.showPage()

    caption(pdf, "Host state")
    rows = [("host-a", GRAY), ("host-b", GRAY), ("host-c", RED)]
    for index, (label, color) in enumerate(rows):
        pdf.setFillColor(color)
        pdf.rect(72, 560 - index * 70, 400, 50, fill=1, stroke=0)
        pdf.setFillColor(white if color == RED else black)
        pdf.setFont("Times-Roman", 14)
        pdf.drawString(90, 578 - index * 70, label)
    pdf.showPage()

    caption(pdf, "Spare racks")
    pdf.setFillColor(GRAY)
    pdf.rect(72, 400, 200, 120, fill=1, stroke=0)
    pdf.showPage()
    caption(pdf, "Unassigned bays")
    pdf.setStrokeColor(black)
    pdf.rect(72, 400, 80, 80, fill=0)
    pdf.rect(170, 400, 80, 80, fill=0)
    pdf.showPage()
    finish(pdf)


def cable_map():
    pdf = start("cable-map.pdf")
    caption(pdf, "Unused panel")
    pdf.setStrokeColor(GRAY)
    pdf.line(80, 400, 400, 400)
    pdf.showPage()

    caption(pdf, "Fabric links")
    pdf.setStrokeColor(RED)
    pdf.setLineWidth(4)
    pdf.line(90, 500, 420, 360)
    pdf.setFillColor(black)
    pdf.setFont("Times-Roman", 18)
    pdf.drawString(430, 348, "7")
    pdf.setFont("Times-Roman", 12)
    pdf.drawString(80, 520, "switch A")
    pdf.showPage()

    caption(pdf, "Top of rack")
    pdf.setFillColor(GRAY)
    pdf.rect(80, 480, 140, 60, fill=1, stroke=0)
    pdf.rect(280, 480, 140, 60, fill=1, stroke=0)
    pdf.setFillColor(black)
    pdf.setFont("Times-Roman", 14)
    pdf.drawString(100, 502, "TOR-1")
    pdf.drawString(300, 502, "TOR-2")
    pdf.setFillColor(ORANGE)
    pdf.drawString(360, 560, "*")
    pdf.showPage()

    caption(pdf, "Paths")
    pdf.setStrokeColor(black)
    pdf.setDash(1, 0)
    pdf.line(80, 500, 240, 500)
    pdf.setDash(4, 3)
    pdf.line(80, 440, 240, 440)
    pdf.setDash(1, 0)
    pdf.setFont("Times-Roman", 12)
    pdf.drawString(250, 494, "core")
    pdf.drawString(250, 434, "lab")
    pdf.showPage()

    caption(pdf, "Dark fiber")
    pdf.setStrokeColor(GRAY)
    pdf.line(80, 400, 300, 520)
    pdf.showPage()
    finish(pdf)


def badge_slide():
    pdf = start("badge-slide.pdf")
    caption(pdf, "Title")
    pdf.setFont("Times-Roman", 12)
    pdf.drawString(72, 680, "Rollout review")
    pdf.showPage()

    caption(pdf, "Pipeline stages")
    labels = ["build", "test", "ship"]
    for index, label in enumerate(labels):
        pdf.setStrokeColor(BLUE if index == 1 else GRAY)
        pdf.setLineWidth(4 if index == 1 else 1)
        pdf.setFillColor(white)
        pdf.rect(70 + index * 160, 480, 130, 70, fill=1, stroke=1)
        pdf.setFillColor(black)
        pdf.setFont("Times-Roman", 14)
        pdf.drawString(100 + index * 160, 508, label)
    pdf.showPage()

    caption(pdf, "Rollout state")
    badges = [("canary", GRAY), ("stable", GREEN), ("hold", GRAY)]
    for index, (label, color) in enumerate(badges):
        pdf.setFillColor(color)
        pdf.roundRect(80 + index * 160, 480, 130, 50, 8, fill=1, stroke=0)
        pdf.setFillColor(white if color == GREEN else black)
        pdf.setFont("Times-Roman", 14)
        pdf.drawString(105 + index * 160, 498, label)
    pdf.showPage()

    caption(pdf, "Notes")
    pdf.setFont("Times-Roman", 12)
    pdf.drawString(72, 680, "No state change on this slide.")
    pdf.showPage()
    caption(pdf, "Appendix")
    pdf.drawString(72, 680, "Figures above are the rollout record.")
    pdf.showPage()
    finish(pdf)


def main():
    prose(
        "backup-window.pdf",
        [
            ("Snapshot retention", ["Snapshot retention is fourteen days. Older copies are deleted after that period."]),
            ("WAL shipping", ["WAL shipping targets the east vault. The west vault is only a cold copy."]),
            ("Backup window", ["The backup window opens at 02:00 UTC. Jobs that miss the window wait for the next day."]),
            ("Full backups", ["Full backups run on Sunday. Incremental copies cover the other mornings."]),
            ("Restore drills", ["Restore drills happen every quarter. A drill counts only when a file is opened from the copy."]),
        ],
    )
    prose(
        "gpu-quota.pdf",
        [
            ("Training jobs", ["Training jobs use the nvidia.com/gpu resource. CPU-only jobs do not request it."]),
            ("Project quota", ["Each project may request four GPUs. A fifth request stays pending."]),
            ("Idle return", ["Idle GPUs return to the pool after thirty minutes. A running process keeps its device."]),
            ("MIG", ["MIG slices are not offered on this cluster. Whole GPUs are the only shape."]),
            ("Device plugin", ["The device plugin is the NVIDIA GPU Operator. Nodes without it advertise no GPU."]),
        ],
    )
    prose(
        "patch-cadence.pdf",
        [
            ("Image freeze", ["Node images freeze on Friday. A change after noon waits for the next build."]),
            ("Inventory", ["The inventory lists host-a, host-b, and host-c before the drain. Names alone do not show which row is marked."]),
            ("Firmware", ["Firmware updates need a drain. The node does not take new pods during that drain."]),
            ("Kernel patches", ["Kernel patches ship on the second Tuesday. Other Tuesdays carry only user-space fixes."]),
            ("Reboot window", ["The reboot window is 04:00 local. Operators avoid noon reboots."]),
        ],
    )
    rack_chart()
    cable_map()
    badge_slide()

    questions = [
        ("p1", "How long are snapshots retained?", "backup-window.pdf", [1]),
        ("p2", "Where does WAL shipping go?", "backup-window.pdf", [2]),
        ("p3", "When does the backup window open, and which day are full backups?", "backup-window.pdf", [3, 4]),
        ("p4", "How often are restore drills?", "backup-window.pdf", [5]),
        ("p5", "Which resource do training jobs use?", "gpu-quota.pdf", [1]),
        ("p6", "How many GPUs may a project request?", "gpu-quota.pdf", [2]),
        ("p7", "When do idle GPUs return to the pool?", "gpu-quota.pdf", [3]),
        ("p8", "Are MIG slices offered?", "gpu-quota.pdf", [4]),
        ("p9", "What is the device plugin?", "gpu-quota.pdf", [5]),
        ("p10", "When do node images freeze?", "patch-cadence.pdf", [1]),
        ("p11", "When do kernel patches ship?", "patch-cadence.pdf", [4]),
        ("p12", "When is the reboot window?", "patch-cadence.pdf", [5]),
        ("d1", "Which quarter has the tallest capacity bar?", "rack-chart.pdf", [1]),
        ("d2", "Which color is the largest traffic slice?", "rack-chart.pdf", [2]),
        ("d3", "Which host row is red?", "rack-chart.pdf", [3]),
        ("d4", "Which port does the red link use?", "cable-map.pdf", [2]),
        ("d5", "Which switch is marked with a star?", "cable-map.pdf", [3]),
        ("d6", "Which path is dashed?", "cable-map.pdf", [4]),
        ("d7", "Which pipeline stage is outlined?", "badge-slide.pdf", [2]),
        ("d8", "Which rollout state is marked green?", "badge-slide.pdf", [3]),
    ]
    lines = []
    for qid, text, document, pages in questions:
        lines.append(json.dumps({
            "id": qid,
            "text": text,
            "relevant_pages": [{"document": document, "page": page} for page in pages],
        }))
    (OUT / "questions.jsonl").write_text("\n".join(lines) + "\n")
    print(f"wrote {len(questions)} questions and 6 pdfs")


if __name__ == "__main__":
    main()
