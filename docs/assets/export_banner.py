"""导出 README 横幅：python docs/assets/export_banner.py

依赖 Pillow 和 Chrome（可用环境变量 CHROME 指定路径）。
"""
import os
import shutil
import subprocess
import tempfile
from concurrent.futures import ThreadPoolExecutor
from pathlib import Path

from PIL import Image

HERE = Path(__file__).resolve().parent
BANNER = (HERE / "banner.html").as_uri()
CHROME = os.environ.get("CHROME") or shutil.which("chrome") or shutil.which("google-chrome") \
    or r"C:\Program Files\Google\Chrome\Application\chrome.exe"
FRAMES, FRAME_MS = 90, 67  # 约 6 秒一个循环
ANIM_SCALE = 1.25  # 动图 1600x1050，直接按目标尺寸渲染
BATCH = 6  # 每次启动 Chrome 渲染的帧数，减少冷启动开销
WORKERS = max(1, min(5, (os.cpu_count() or 4) // 4))


def shot(tmp: Path, name: str, url: str, scale: float, rows: int = 1) -> Path:
    out = tmp / f"{name}.png"
    subprocess.run([
        CHROME, "--headless", "--allow-file-access-from-files", "--hide-scrollbars",
        f"--user-data-dir={tmp / ('profile-' + name)}", f"--force-device-scale-factor={scale}",
        f"--window-size=1280,{840 * rows}", "--default-background-color=00000000",
        "--virtual-time-budget=3000", f"--screenshot={out}", url,
    ], check=True, capture_output=True, timeout=120)
    return out


def batch(tmp: Path, start: int) -> list[Image.Image]:
    """把连续几帧用 iframe 竖排在一个页面里，一次截图后切开。"""
    ids = range(start, min(start + BATCH, FRAMES))
    page = tmp / f"b{start:03d}.html"
    page.write_text("<!doctype html><style>*{margin:0}iframe{display:block;border:0;width:1280px;height:840px}</style>"
                    + "".join(f'<iframe src="{BANNER}?t={i / FRAMES:.6f}"></iframe>' for i in ids), encoding="utf-8")
    with Image.open(shot(tmp, page.stem, page.as_uri(), ANIM_SCALE, len(ids))) as im:
        sheet = im.convert("RGBA")
    w, h = int(1280 * ANIM_SCALE), int(840 * ANIM_SCALE)
    frames = [sheet.crop((0, k * h, w, (k + 1) * h)) for k in range(len(ids))]
    for i, f in zip(ids, frames):
        # 标题区域没有亮色像素，说明页面脚本报错、画面为空
        if f.convert("L").crop((60, 250, 620, 400)).getextrema()[1] < 200:
            raise RuntimeError(f"第 {i} 帧为空白，请检查 banner.html 的脚本错误")
    return frames


with tempfile.TemporaryDirectory(ignore_cleanup_errors=True) as d:
    tmp = Path(d)
    with Image.open(shot(tmp, "static", BANNER, 2)) as im:
        im.save(HERE / "banner.webp", quality=92, method=6)
    with ThreadPoolExecutor(WORKERS) as pool:
        frames = [f for b in pool.map(lambda i: batch(tmp, i), range(0, FRAMES, BATCH)) for f in b]
    frames[0].save(HERE / "banner-animated.webp", save_all=True, append_images=frames[1:],
                   duration=FRAME_MS, loop=0, quality=75, method=2)

for f in ("banner.webp", "banner-animated.webp"):
    print(f, f"{(HERE / f).stat().st_size / 1024:.0f} KB")
