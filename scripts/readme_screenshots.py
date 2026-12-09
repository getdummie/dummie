#!/usr/bin/env python3
import argparse
import os
import sys
import tempfile
from pathlib import Path

from PIL import Image, ImageDraw
from playwright.sync_api import TimeoutError as PlaywrightTimeout
from playwright.sync_api import sync_playwright

LINE_COLOR = (128, 128, 128)
NO_MOTION = """
*, *::before, *::after {
  transition: none !important;
  animation: none !important;
  caret-color: transparent !important;
}
"""


def pages(vm):
    out = {
        "dashboard": "/dashboard",
        "vms": "/vms",
        "recipes": "/recipes",
        "integrations": "/integrations",
        "destination-groups": "/admin/model/destination-groups",
        "llm-usage": "/admin/model/llm-usage",
        "audit-logs": "/admin/model/audit-logs",
    }
    if vm:
        out |= {
            "vm": f"/vms/{vm}",
            "workspace": f"/vms/{vm}/workspace",
            "console": f"/vms/{vm}/console",
            "desktop": f"/vms/{vm}/desktop",
        }
    return out


def sign_in(page, base, email, password):
    page.goto(f"{base}/signin", wait_until="load")
    page.fill("#identifier", email)
    page.fill("#password", password)
    with page.expect_response(lambda r: r.url.endswith("/api/v1/signin")) as resp:
        page.click("button[type=submit]")
    if not resp.value.ok:
        sys.exit(f"sign in failed: HTTP {resp.value.status}")
    page.wait_for_url(lambda url: "/signin" not in url)


def settle(page, timeout):
    # consoles and workspaces hold sockets open, so network idle may never come
    try:
        page.wait_for_load_state("networkidle", timeout=timeout)
    except PlaywrightTimeout:
        pass


def capture(ctx, base, path, mode, dest, wait_ms):
    page = ctx.new_page()
    page.emulate_media(color_scheme=mode, reduced_motion="reduce")
    page.add_init_script(
        f"""
        localStorage.setItem('nuxt-color-mode', '{mode}');
        localStorage.setItem('dummie:sidebar-expanded', 'true');
        """
    )
    page.goto(f"{base}{path}", wait_until="load")
    page.add_style_tag(content=NO_MOTION)
    settle(page, 10_000)
    page.wait_for_timeout(wait_ms)
    page.screenshot(path=dest)
    page.close()


def stitch(light, dark, dest):
    a = Image.open(light).convert("RGB")
    b = Image.open(dark).convert("RGB")
    w, h = a.size
    b = b.resize((w, h)) if b.size != a.size else b
    big = (w * 2, h * 2)

    mask = Image.new("L", big, 0)
    ImageDraw.Draw(mask).polygon([(0, 0), (big[0], 0), (0, big[1])], fill=255)
    img = Image.composite(a, b, mask.resize((w, h), Image.Resampling.LANCZOS))

    line = Image.new("L", big, 0)
    ImageDraw.Draw(line).line([(big[0], 0), (0, big[1])], fill=255, width=2)
    img.paste(Image.new("RGB", (w, h), LINE_COLOR), (0, 0), line.resize((w, h), Image.Resampling.LANCZOS))
    img.save(dest, optimize=True)


def main():
    p = argparse.ArgumentParser(description="README screenshots, light and dark split on a diagonal")
    p.add_argument("--base-url", default="http://localhost:1323")
    p.add_argument("--vm", help="VM id for the vm, workspace, console and desktop pages")
    p.add_argument("--only", nargs="*", help="page names to capture, default all")
    p.add_argument("--width", type=int, default=1600)
    p.add_argument("--height", type=int, default=1000)
    p.add_argument("--scale", type=float, default=2)
    p.add_argument("--wait", type=int, default=1500, help="ms to wait before each screenshot")
    p.add_argument("--out", default="docs/screenshots")
    p.add_argument("--email", default=os.environ.get("DUMMIE_EMAIL"))
    p.add_argument("--password", default=os.environ.get("DUMMIE_PASSWORD"))
    args = p.parse_args()

    if not args.email or not args.password:
        sys.exit("set DUMMIE_EMAIL and DUMMIE_PASSWORD, or pass --email and --password")

    targets = pages(args.vm)
    if args.only:
        unknown = set(args.only) - targets.keys()
        if unknown:
            sys.exit(f"unknown pages: {', '.join(sorted(unknown))} (vm pages need --vm)")
        targets = {k: v for k, v in targets.items() if k in args.only}
    if not args.vm:
        print("no --vm given, skipping vm, workspace, console and desktop", file=sys.stderr)

    base = args.base_url.rstrip("/")
    out = Path(args.out)
    out.mkdir(parents=True, exist_ok=True)

    with sync_playwright() as pw, tempfile.TemporaryDirectory() as tmp:
        browser = pw.chromium.launch()
        ctx = browser.new_context(
            viewport={"width": args.width, "height": args.height},
            device_scale_factor=args.scale,
        )
        sign_in(ctx.new_page(), base, args.email, args.password)

        for name, path in targets.items():
            shots = {}
            for mode in ("light", "dark"):
                shots[mode] = f"{tmp}/{name}-{mode}.png"
                capture(ctx, base, path, mode, shots[mode], args.wait)
            stitch(shots["light"], shots["dark"], out / f"{name}.png")
            print(f"{out / name}.png")

        browser.close()


if __name__ == "__main__":
    main()
