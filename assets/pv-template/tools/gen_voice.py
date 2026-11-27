"""voice.json の台詞を Gemini TTS で声にし、assets/voice/ に保存する。

voice.json:
  {"speed": 1.15, "lines": [{"id": "n1", "voice": "Charon", "text": "…"}, …]}
  id は英数字とハイフン・下線(assets/voice/<id>.wav になる)。台詞の数・順番・誰の声かは自由

- モデル: gemini-3.8-flash-tts。**本文だけを渡す**(読み方の指示を書くと、指示まで読み上げてしまう)。
  読み方は声の種類(voice)と句読点(、。……)で調整する
- 各台詞を -16 LUFS にそろえて assets/voice/base/<id>.wav に保存し、speed 倍(音の高さは変えない)に
  速めたものを assets/voice/<id>.wav に書く。長さは assets/voice/manifest.json に記録する
- 本文と声が前回と同じ台詞は TTS を呼び直さない(--force で全部作り直す)。速さだけ変えたときは base から作り直す
- API キーは環境変数 GEMINI_API_KEY(なければ、上のフォルダにある .env の GEMINI_API_KEY。プロジェクトのルートに置く)。キーは表示しない

使い方: python3 tools/gen_voice.py [--force]
"""
import argparse
import base64
import hashlib
import json
import os
import re
import subprocess
import sys
import time
import urllib.error
import urllib.request

HERE = os.path.dirname(os.path.abspath(__file__))
ROOT = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))
MODEL = "gemini-3.8-flash-tts"
API = f"https://generativelanguage.googleapis.com/v1beta/models/{MODEL}:generateContent"
OUT = os.path.join(ROOT, "assets", "voice")
BASE = os.path.join(OUT, "base")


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


ID_OK = re.compile(r"^[A-Za-z0-9_-]+$")


def lines(d):
    """(id, 本文, 声) の一覧"""
    out, seen = [], set()
    for i, l in enumerate(d.get("lines", [])):
        id, text, voice = l.get("id", ""), (l.get("text") or "").strip(), l.get("voice", "")
        if not ID_OK.match(id) or id in seen:
            sys.exit(f"voice.json の lines[{i}] の id が正しくないか重複しています: {id!r}")
        if not text or not voice:
            sys.exit(f"voice.json の {id} に text か voice がありません")
        seen.add(id)
        out.append((id, text, voice))
    if not out:
        sys.exit("voice.json に台詞(lines)がありません")
    return out


def tts(key, text, voice, retries=3):
    body = {
        "contents": [{"parts": [{"text": text}]}],
        "generationConfig": {
            "responseModalities": ["AUDIO"],
            "speechConfig": {"voiceConfig": {"prebuiltVoiceConfig": {"voiceName": voice}}},
        },
    }
    req = urllib.request.Request(API, data=json.dumps(body).encode(),
                                 headers={"Content-Type": "application/json", "x-goog-api-key": key})
    for attempt in range(retries):
        try:
            with urllib.request.urlopen(req, timeout=180) as r:
                data = json.load(r)
            part = data["candidates"][0]["content"]["parts"][0]["inlineData"]
            return part["mimeType"], base64.b64decode(part["data"])
        except (urllib.error.HTTPError, urllib.error.URLError, KeyError, TimeoutError) as e:
            msg = e.read().decode()[:300] if isinstance(e, urllib.error.HTTPError) else repr(e)
            print(f"  失敗 ({attempt + 1}/{retries}): {msg}", file=sys.stderr)
            time.sleep(3 * (attempt + 1))
    sys.exit("TTS に失敗しました")


def duration(path):
    r = subprocess.run(["ffprobe", "-v", "error", "-show_entries", "format=duration", "-of", "csv=p=0", path],
                       capture_output=True, text=True, check=True)
    return float(r.stdout.strip())


def main():
    ap = argparse.ArgumentParser()
    ap.add_argument("--force", action="store_true")
    args = ap.parse_args()
    d = json.load(open(os.path.join(ROOT, "voice.json")))
    os.makedirs(BASE, exist_ok=True)
    man_path = os.path.join(OUT, "manifest.json")
    manifest = json.load(open(man_path)) if os.path.exists(man_path) else {}
    speed = float(d.get("speed", 1.0))
    key = None
    for id, text, voice in lines(d):
        h = hashlib.sha1(f"{MODEL}|{voice}|{text}".encode()).hexdigest()[:12]
        base = os.path.join(BASE, f"{id}.wav")
        wav = os.path.join(OUT, f"{id}.wav")
        old = manifest.get(id, {})
        if args.force or old.get("hash") != h or not os.path.exists(base):
            key = key or api_key()
            print(f"tts {id} [{voice}] {text}")
            mime, raw = tts(key, text, voice)
            src = os.path.join(BASE, f"{id}.raw")
            with open(src, "wb") as f:
                f.write(raw)
            # WAV ならそのまま、生の PCM(audio/L16)なら 24 kHz モノラルとして読む。前後の無音を切り、-16 LUFS にそろえる
            inp = ["-i", src] if "wav" in mime else ["-f", "s16le", "-ar", "24000", "-ac", "1", "-i", src]
            flt = ("silenceremove=start_periods=1:start_threshold=-50dB,"
                   "areverse,silenceremove=start_periods=1:start_threshold=-50dB,areverse,"
                   "loudnorm=I=-16:TP=-1.5:LRA=11")
            subprocess.run(["ffmpeg", "-loglevel", "error", "-y", *inp, "-af", flt, "-ar", "48000", base], check=True)
            os.remove(src)
        elif old.get("speed") == speed and os.path.exists(wav):
            print(f"skip {id}")
            continue
        # 速さを変える(atempo は音の高さを保つ)
        subprocess.run(["ffmpeg", "-loglevel", "error", "-y", "-i", base, "-af", f"atempo={speed}", wav], check=True)
        manifest[id] = {"file": f"assets/voice/{id}.wav", "text": text, "voice": voice, "speed": speed,
                        "duration": round(duration(wav), 3), "hash": h}
        print(f"  {id} -> {manifest[id]['duration']} s (x{speed})")
    ids = {i for i, _, _ in lines(d)}
    manifest = {k: v for k, v in manifest.items() if k in ids}  # voice.json から消した台詞は manifest からも消す
    with open(man_path, "w") as f:
        json.dump(manifest, f, ensure_ascii=False, indent=2)
    total = sum(manifest[i]["duration"] for i in ids)
    print(f"manifest: {len(ids)} lines, {total:.1f} s of speech")


if __name__ == "__main__":
    main()
