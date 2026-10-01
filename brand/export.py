#!/usr/bin/env python3
"""从 brand/ 的 SVG 源导出各处位图图标。

用法（仓库根执行）：

    python3 -m pip install cairosvg pillow
    python3 brand/export.py

设计约定见 brand/README.md：完整版给大尺寸用，简化版只用于 favicon 档位。
本脚本是唯一的导出入口——改图标改 SVG，然后跑这里，不要手改各目标 `logo.png`。
"""

from __future__ import annotations

import io
import sys
from pathlib import Path

try:
    import cairosvg
    from PIL import Image
except ImportError:  # pragma: no cover - 依赖缺失时给出可执行的指引
    print("缺少依赖：python3 -m pip install cairosvg pillow", file=sys.stderr)
    raise SystemExit(1)

ROOT = Path(__file__).resolve().parent.parent
BRAND = ROOT / "brand"
FULL_SVG = BRAND / "gopanel-icon.svg"
SMALL_SVG = BRAND / "gopanel-icon-small.svg"

# 渲染放大倍率：先按 4 倍渲染再缩到目标尺寸，保证边缘抗锯齿质量
SUPERSAMPLE = 4


def render(svg: Path, size: int) -> Image.Image:
    """把 SVG 渲染为指定边长的 RGBA 位图。"""
    raw = cairosvg.svg2png(
        url=str(svg), output_width=size * SUPERSAMPLE, output_height=size * SUPERSAMPLE
    )
    return Image.open(io.BytesIO(raw)).convert("RGBA").resize((size, size), Image.LANCZOS)


def save_png(image: Image.Image, path: Path, size: int) -> None:
    path.parent.mkdir(parents=True, exist_ok=True)
    image.resize((size, size), Image.LANCZOS).save(path, optimize=True)
    print(f"  {path.relative_to(ROOT)}  {size}x{size}  {path.stat().st_size} bytes")


def save_ico(image: Image.Image, path: Path, sizes: tuple[int, ...]) -> None:
    path.parent.mkdir(parents=True, exist_ok=True)
    base = image.resize((max(sizes), max(sizes)), Image.LANCZOS)
    base.save(path, format="ICO", sizes=[(s, s) for s in sizes])
    print(f"  {path.relative_to(ROOT)}  {sorted(sizes)}  {path.stat().st_size} bytes")


def main() -> int:
    for svg in (FULL_SVG, SMALL_SVG):
        if not svg.is_file():
            print(f"缺少图标源文件：{svg}", file=sys.stderr)
            return 1

    full = render(FULL_SVG, 512)
    small = render(SMALL_SVG, 512)

    print("完整版（≥128px）：")
    save_png(full, ROOT / "logo.png", 512)
    save_png(full, ROOT / "frontend/vitepress/public/logo.png", 512)
    save_png(full, ROOT / "frontend/management/public/logo.png", 512)

    print("简化版（favicon 档位）：")
    save_ico(small, ROOT / "frontend/management/public/favicon.ico", (16, 32, 48))
    save_png(small, ROOT / "frontend/management/public/favicon-512.png", 512)

    print("完成。矢量源同时供官网 favicon 直接引用：frontend/vitepress/public/logo.svg")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
