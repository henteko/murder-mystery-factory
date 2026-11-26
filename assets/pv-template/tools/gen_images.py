"""art/prompts.json のイラストを Gemini(Nano Banana)で作り、assets/img/<id>.png に保存する。

- API キーは環境変数 GEMINI_API_KEY(なければ、上のフォルダにある .env の GEMINI_API_KEY。プロジェクトのルートに置く)。キーは表示しない
- "ref" を持つ画像は、その id の画像を参考画像として渡す(絵柄・光・背景を揃えるため)。参考画像を先に作る
- 既にある画像は作り直さない(--force で作り直す)。特定の画像だけ: --only kaichou,kurose

使い方: python3 tools/gen_images.py [--force] [--only id,id]
"""
import argparse
import base64
import json
import os
import sys
import time
import urllib.error
import urllib.request

HERE = os.path.dirname(os.path.abspath(__file__))
ROOT = os.path.dirname(HERE)
API = "https://generativelanguage.googleapis.com/v1beta/models/{model}:generateContent"


def api_key():
    """GEMINI_API_KEY を、環境変数か、上のフォルダにある .env(プロジェクトのルート)から読む。キーは表示しない。"""
    key = os.environ.get("GEMINI_API_KEY")
    if key:
        return key
    for start in (os.getcwd(), HERE):
        d = os.path.abspath(start)
        while True:
            p = os.path.join(d, ".env")
            if os.path.isfile(p):
                for line in open(p, encoding="utf-8"):
                    line = line.strip()
                    if line.startswith("export "):
                        line = line[len("export "):].strip()
                    if line.startswith("GEMINI_API_KEY="):
                        v = line.split("=", 1)[1].strip().strip('"').strip("'")
                        if v:
                            return v
            parent = os.path.dirname(d)
            if parent == d:
                break
            d = parent
    sys.exit("GEMINI_API_KEY がありません(プロジェクトのルートの .env か、環境変数に書いてください)")


def generate(model, key, prompt, aspect, ref_png=None, retries=3):
    parts = []
    if ref_png:
        parts.append({"inline_data": {"mime_type": "image/png", "data": base64.b64encode(ref_png).decode()}})
    parts.append({"text": prompt})
    body = {
        "contents": [{"role": "user", "parts": parts}],
        "generationConfig": {"responseModalities": ["IMAGE"], "imageConfig": {"aspectRatio": aspect}},
    }
    req = urllib.request.Request(API.format(model=model), data=json.dumps(body).encode(),
                                 headers={"Content-Type": "application/json", "x-goog-api-key": key})
    for attempt in range(retries):
        try:
            with urllib.request.urlopen(req, timeout=180) as r:
                data = json.load(r)
            for cand in data.get("candidates", []):
                for p in cand.get("content", {}).get("parts", []):
                    blob = p.get("inline_data") or p.get("inlineData")
                    if blob:
                        return base64.b64decode(blob["data"])
            reason = [c.get("finishReason") for c in data.get("candidates", [])] or data.get("promptFeedback")
            raise RuntimeError(f"画像が返らなかった: {reason}")
        except (urllib.error.HTTPError, urllib.error.URLError, RuntimeError, TimeoutError) as e:
            msg = e.read().decode()[:300] if isinstance(e, urllib.error.HTTPError) else str(e)
            print(f"  失敗 ({attempt + 1}/{retries}): {msg}", file=sys.stderr)
            time.sleep(3 * (attempt + 1))
    raise SystemExit("生成に失敗しました")


def main():
    ap = argparse.ArgumentParser()
    ap.add_argument("--force", action="store_true")
    ap.add_argument("--only", default="")
    args = ap.parse_args()
    spec = json.load(open(os.path.join(ROOT, "art", "prompts.json")))
    only = {x for x in args.only.split(",") if x}
    key = api_key()
    out_dir = os.path.join(ROOT, "assets", "img")
    os.makedirs(out_dir, exist_ok=True)
    # 参考画像を持たないものから先に作る
    for img in sorted(spec["images"], key=lambda i: "ref" in i):
        if only and img["id"] not in only:
            continue
        out = os.path.join(out_dir, img["id"] + ".png")
        if os.path.exists(out) and not args.force:
            print(f"skip {img['id']} (既にある)")
            continue
        ref = None
        if img.get("ref"):
            ref_path = os.path.join(out_dir, img["ref"] + ".png")
            if not os.path.exists(ref_path):
                sys.exit(f"参考画像 {img['ref']} がありません。先に作ってください")
            ref = open(ref_path, "rb").read()
        print(f"generate {img['id']} ({img['aspect']})")
        png = generate(spec["model"], key, img["prompt"] + "\n\n" + spec["style"], img["aspect"], ref)
        with open(out, "wb") as f:
            f.write(png)
        print(f"  -> {os.path.relpath(out, ROOT)} ({len(png) // 1024} KB)")


if __name__ == "__main__":
    main()
