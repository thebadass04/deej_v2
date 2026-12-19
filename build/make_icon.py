"""Draws appicon.png and windows/icon.ico. Needs Pillow: python build/make_icon.py"""
from pathlib import Path

from PIL import Image, ImageDraw

HERE = Path(__file__).parent
S = 1024
FADERS = [(0.24, 0.62, "#5865f2"), (0.50, 0.34, "#2fce6c"), (0.76, 0.52, "#f0b429")]


def draw(size, simple):
    """Small sizes get thicker shapes, or they blur into grey."""
    img = Image.new("RGBA", (S, S))
    d = ImageDraw.Draw(img)
    edge = 0 if simple else 40
    d.rounded_rectangle((edge, edge, S - edge, S - edge), 210, "#1e2125")
    slot, cap_w, cap_h = (110, 250, 190) if simple else (64, 206, 150)
    top, bottom = 170, S - 170
    for x, level, colour in FADERS:
        x, y = x * S, top + level * (bottom - top)
        d.rounded_rectangle((x - slot / 2, top, x + slot / 2, bottom), slot / 2, "#08090a")
        d.rounded_rectangle((x - slot / 2, y, x + slot / 2, bottom), slot / 2, colour)
        d.rounded_rectangle((x - cap_w / 2, y - cap_h / 2, x + cap_w / 2, y + cap_h / 2), 34, "#eef0f2")
        if not simple:
            d.rectangle((x - cap_w / 2, y - 13, x + cap_w / 2, y + 13), colour)
    return img.resize((size, size), Image.LANCZOS)


draw(1024, False).save(HERE / "appicon.png")
sizes = [16, 20, 24, 32, 48, 64, 128, 256]
images = [draw(s, s <= 32) for s in sizes]
images[-1].save(HERE / "windows" / "icon.ico", sizes=[(s, s) for s in sizes], append_images=images[:-1])
