"""Generate Microsoft Store visual assets from the shared UniqueOSS logo."""
from pathlib import Path

from PIL import Image

desktop = Path(__file__).resolve().parents[1]
out = desktop / "store" / "assets"
out.mkdir(parents=True, exist_ok=True)
source = desktop.parent / "extension" / "media" / "icon.png"
icon = Image.open(source).convert("RGBA")
for name, pixels in [("Square44x44Logo", 44), ("Square150x150Logo", 150), ("StoreLogo", 50)]:
    icon.resize((pixels, pixels), Image.Resampling.LANCZOS).save(out / f"{name}.png", optimize=True)
icon.save(out / "AppIcon.ico", sizes=[(16, 16), (32, 32), (48, 48)], bitmap_format="bmp")
