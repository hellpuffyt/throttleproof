"""Run the commands below and draw what they print as PNG files. Nothing is edited.

uv run --with pillow==12.0.0 python tools/screenshots.py            # or name the pictures to make

Needs macOS for its Menlo font, Go, and Docker for the second picture.
"""

import os
import subprocess
import sys
from pathlib import Path

from PIL import Image, ImageDraw, ImageFont

ROOT = Path(__file__).resolve().parent.parent
IMAGES = ROOT / "docs" / "images"
FONT = "/System/Library/Fonts/Menlo.ttc"
THEMES = {"dark": ("#0d1117", "#e6edf3", "#9198a1"), "light": ("#ffffff", "#1f2328", "#59636e")}

WORK = "--cpu-ms 120 --rps 1.5 --threads 2 --split 2"
SHOTS = {
    "predict": f"throttleproof predict {WORK} \\\n    --limit 0.6 --target-p99 300",
    "kernel": f"scripts/validate.sh 40 100 0 {WORK}",
    "social-preview": f"throttleproof predict {WORK} --limit 0.6",
}


def capture(command):
    env = {"PATH": f"{ROOT}:/opt/homebrew/bin:/usr/local/bin:/usr/bin:/bin", "HOME": str(Path.home())}
    if "IMAGE" in os.environ:
        env["IMAGE"] = os.environ["IMAGE"]
    result = subprocess.run(["sh", "-c", command], cwd=ROOT, env=env, capture_output=True, text=True)
    assert not result.stderr, result.stderr
    text = f"$ {command}\n{result.stdout}".rstrip("\n")
    assert str(Path.home()) not in text, text
    return text.split("\n")


def draw(lines, target, theme, scale=2.0, size=None):
    """Draw at double size. With `size`, use a canvas of exactly that size and add the project's name."""
    back, text, dim = THEMES[theme]
    regular, bold = (ImageFont.truetype(FONT, round(14 * scale), index=i) for i in (0, 1))
    advance, line_height, margin = regular.getlength("M"), round(21 * scale), round(20 * scale)
    width = int(max(map(len, lines)) * advance) + 2 * margin
    image = Image.new("RGB", size or (width, len(lines) * line_height + 2 * margin), back)
    pen = ImageDraw.Draw(image)
    x = y = margin
    if size:
        x, y = 60, 210
        assert x + max(map(len, lines)) * advance <= size[0] - 40
        pen.text((x, 24), "throttleproof", font=ImageFont.truetype(FONT, 84, index=1), fill=text)
        pen.text((x, 132), "What does this CPU limit cost?", font=ImageFont.truetype(FONT, 36), fill=dim)
    command = True
    for line in lines:
        pen.text((x, y), line, font=bold if command else regular, fill=text)
        command = command and line.endswith("\\")
        y += line_height
    image.save(target, optimize=True)


subprocess.run(["go", "build"], cwd=ROOT, check=True)
IMAGES.mkdir(parents=True, exist_ok=True)
for name in sys.argv[1:] or SHOTS:
    lines = capture(SHOTS[name])
    if name == "social-preview":
        draw(lines, IMAGES / f"{name}.png", "dark", scale=1.42, size=(1280, 640))
    else:
        for theme in THEMES:
            draw(lines, IMAGES / f"{name}-{theme}.png", theme)
