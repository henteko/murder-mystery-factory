"""pv.json と assets/voice/manifest.json から PV の HTML(index.html と compositions/*.html)を作る。

ファクトリーは pv.json を書き、tools/gen_voice.py(声)→ このスクリプトの順に実行する。HTML を直接編集しない。
- 時間割はナレーションと証言の声の長さで決まる(声が時計)。証言は 1〜6 件
- 場面: あらすじ → 事件(時計が変わる)→ 巻き戻し(時計が逆回転し、1枚目の時刻になる)→ 証言(本人の声、黒塗りの秘密)
        → 集束(証言が事件の時刻に集まる)→ 嘘 → タイトル → エンドカード。場面の切り替えに稲光
- bgm: {"src", "offset": 最初の拍の秒数, "rate": 120 / BPM, "volume"}。null なら BGM なし

使い方: python3 tools/build.py
"""
import html
import json
import os
import sys

ROOT = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))
INK, RED, NIGHT, FLASH = "#f2eee6", "#d7263d", "#06080e", "#dfe8ff"
THREAD_Y, MARK_SCREEN_X, LEFT = 820, 1608, 96
# 効果音の山場の位置(秒)。npx hyperframes audio <file> --json の moments.peak
PEAK = {"impact-bass-1": 0.073, "whoosh-cinematic": 2.503, "whoosh-short": 0.162, "riser": 3.472,
        "glitch-1": 0.82, "pop": 0.12}
SFX_LEN = {"impact-bass-1": 2.12, "whoosh-cinematic": 4.3, "whoosh-short": 0.57, "riser": 4.3,
           "glitch-1": 2.6, "pop": 0.72}


def esc(s):
    return html.escape(str(s), quote=True)


def jattr(obj):
    return json.dumps(obj, ensure_ascii=False).replace("'", "&#39;")


def r(x):
    return round(x, 3)


def write(path, text):
    full = os.path.join(ROOT, path)
    os.makedirs(os.path.dirname(full), exist_ok=True)
    with open(full, "w") as f:
        f.write(text)


def frac(text, word, default=0.85):
    """本文の中で word が始まる位置の割合(読み上げの時刻の目安)"""
    i = text.find(word) if word else -1
    return i / max(1, len(text)) if i >= 0 else default


SCENE_ROOT_CSS = f"""    #root {{
      position: absolute;
      inset: 0;
      font-family: "Noto Sans JP", sans-serif;
      color: {INK};
      overflow: hidden;
    }}"""


def scene(cid, variables, css, body, script):
    return f"""<template>
  <style>
{SCENE_ROOT_CSS}
{css}
  </style>
  <div
    id="root"
    data-composition-id="{cid}"
    data-width="1920"
    data-height="1080"
    data-composition-variables='{jattr(variables)}'
  >
{body}
  </div>
  <script>
{script}
    window.__timelines["{cid}"] = tl;
  </script>
</template>
"""


def var(id, label, default):
    return {"id": id, "type": "string", "label": label, "default": default}


# ================================================================ 時間割
def schedule(d, V):
    """各場面の開始時刻(絶対秒)と、場面内の出来事の時刻を決める"""
    s = {}
    n = d["narration"]
    # あらすじ: 0.2 s に稲光、0.5 s から1文ずつ(間 0.15 s)
    t = 0.5
    s["open_lines"] = []
    for i in range(len(n["opening"])):
        s["open_lines"].append(t)
        t += V[f"open{i + 1}"] + 0.15
    s["row_at"] = s["open_lines"][-1]  # 最後の文で顔が並ぶ
    s["hook"] = r(t)
    # 事件: 0.2 s から読み上げ、flip_word で時計が変わる
    hv = s["hook"] + 0.2
    s["hook_vo"] = hv
    s["flip"] = r(hv + V["hook"] * frac(n["hook"], d["hook"].get("flip_word")))
    s["axis"] = r(max(hv + V["hook"] + 0.45, s["flip"] + 1.6))
    s["hook_dur"] = r(s["axis"] - s["hook"])
    # 巻き戻し(axis の頭): 0.2 s から読み上げ、0.6〜2.6 s で逆回転
    s["rewind_vo"] = s["axis"] + 0.2
    rewind = max(0.2 + V["rewind"] + 0.15, 3.4)
    # 証言: ピン 0.05、肖像 0.2、声 0.45、声の終わり + 0.15 で黒塗り。最短 2.6 s
    cards, t = [], rewind
    for i in range(len(d["testimonies"])):
        v0 = t + 0.45
        v1 = v0 + V[f"t{i + 1}"]
        end = max(t + 2.6, v1 + 1.05)  # 判が押されてから 0.6 s 見せて次へ
        cards.append({"T": r(t), "vo": r(v0), "vo_end": r(v1), "stamp": r(v1 + 0.15), "end": r(end)})
        t = end
    s["cards"] = cards
    s["pull"] = r(t)  # 集束(axis 内の時刻)
    s["payoff_vo"] = s["axis"] + t + 0.1
    s["arc_land"] = r(t + 1.4)
    s["axis_dur"] = r(max(t + 2.6, 0.1 + V["payoff"] + 0.4 + t))
    s["lie"] = r(s["axis"] + s["axis_dur"])
    s["lie_vo"] = s["lie"] + 0.15
    s["lie_word"] = r(0.15 + V["lie"] * frac(n["lie"], d["lie"]["word"]))  # lie 内の時刻
    s["lie_dur"] = r(max(2.4, 0.15 + V["lie"] + 0.6))
    s["title"] = r(s["lie"] + s["lie_dur"])
    s["title_vo"] = s["title"] + 0.45
    s["title_dur"] = r(max(3.0, 0.45 + V["title"] + 0.6))
    # 副題の頭(「〜」は読まないので除く)をナレーションが読む時刻(title 内)
    sub = d["subtitle"].strip("〜~ ")[:2]
    s["title_sub"] = r(max(1.0, 0.45 + V["title"] * frac(n["title"], sub, default=0.5)))
    # あらすじの舞台の文(2文目)で、館を六角形で囲む
    s["hex_at"] = s["open_lines"][min(1, len(s["open_lines"]) - 1)]
    s["end"] = r(s["title"] + s["title_dur"])
    s["end_vo"] = s["end"] + 0.3
    s["end_dur"] = r(max(3.8, 0.3 + V["end"] + 2.0))
    s["total"] = r(s["end"] + s["end_dur"])
    s["rewind"] = rewind
    # 稲光: あらすじの頭、巻き戻しの頭、嘘の頭、タイトルの頭
    s["flashes"] = [0.2, s["axis"], s["lie"], s["title"] + 0.3]
    return s


# ================================================================ 背景(館の夜景、幕、稲光)
def backdrop(d, s):
    total = s["total"]
    css = f"""    #bd-img {{ position: absolute; left: 0; top: 0; width: 1920px; height: 1080px; object-fit: cover; }}
    #bd-veil {{ position: absolute; inset: 0; background: {NIGHT}; }}
    #bd-flash {{ position: absolute; inset: 0; background: {FLASH}; }}"""
    body = f"""    <img id="bd-img" class="clip" data-start="0" data-duration="{total}" src="{esc(d['key_visual'])}" data-var-src="key_visual" alt="" data-layout-ignore />
    <div id="bd-veil" class="clip" data-start="0" data-duration="{total}" data-layout-ignore></div>
    <div id="bd-flash" class="clip" data-start="0" data-duration="{total}" data-layout-ignore></div>"""
    flashes = "\n".join(
        f"""    tl.to("#bd-flash", {{ opacity: 0.75, duration: 0.04, ease: "none" }}, {f});
    tl.to("#bd-flash", {{ opacity: 0.08, duration: 0.08, ease: "none" }}, {r(f + 0.04)});
    tl.to("#bd-flash", {{ opacity: 0.5, duration: 0.04, ease: "none" }}, {r(f + 0.14)});
    tl.to("#bd-flash", {{ opacity: 0, duration: 0.5, ease: "power2.out" }}, {r(f + 0.18)});"""
        for f in s["flashes"])
    a = s["axis"]
    script = f"""    gsap.set("#bd-veil", {{ opacity: 0.3 }});
    gsap.set("#bd-flash", {{ opacity: 0 }});
    const tl = gsap.timeline({{ paused: true }});
    // 全体でゆっくり寄る。幕の濃さは場面で変える
    tl.fromTo("#bd-img", {{ scale: 1.04, transformOrigin: "50% 45%" }}, {{ scale: 1.2, duration: {total}, ease: "none" }}, 0);
    tl.fromTo("#bd-veil", {{ opacity: 0.3 }}, {{ opacity: 0.5, duration: 0.6, ease: "power2.inOut" }}, {r(s['hook'] - 0.3)});
    tl.to("#bd-veil", {{ opacity: 0.74, duration: 0.6, ease: "power2.inOut" }}, {r(a + 0.3)});
    tl.to("#bd-veil", {{ opacity: 0.86, duration: 0.3, ease: "power2.inOut" }}, {r(s['lie'] - 0.15)});
    tl.to("#bd-veil", {{ opacity: 0.25, duration: 0.4, ease: "power2.out" }}, {r(s['title'] + 0.2)});
    tl.to("#bd-veil", {{ opacity: 0.62, duration: 0.4, ease: "power2.inOut" }}, {r(s['end'] - 0.2)});
    // 稲光
{flashes}"""
    return scene("backdrop", [var("key_visual", "キービジュアル", d["key_visual"])], css, body, script)


# ================================================================ あらすじ: 5人の顔
def opening(d, s):
    h, ts = d["hook"], d["testimonies"]
    people = [(t["img"], t["name"]) for t in ts]
    people.insert(len(people) // 2, (h["victim_img"], h["victim_name"]))
    dur = s["hook"]
    size = 250 if len(people) <= 5 else 210
    row_at = s["row_at"]
    css = f"""    #op-row {{ position: absolute; left: 160px; top: 300px; display: flex; gap: 36px; }}
    .op-p {{ width: {size}px; }}
    .op-p img {{ display: block; width: {size}px; height: {size}px; object-fit: cover; border: 8px solid {INK}; box-shadow: 0 18px 36px rgba(0, 0, 0, 0.55); }}
    .op-p.victim img {{ border-color: {RED}; }}
    .op-n {{ margin-top: 14px; font-size: 36px; font-weight: 900; letter-spacing: 0.06em; }}
    #op-hex {{ position: absolute; inset: 0; }}
    #op-hex-line {{ fill: none; stroke: {RED}; stroke-width: 5; stroke-linejoin: round; }}"""
    items = "\n".join(
        f'      <div id="op-p{i + 1}" class="op-p{" victim" if img == h["victim_img"] else ""}"><img src="{esc(img)}" alt="" /><div class="op-n">{esc(name)}</div></div>'
        for i, (img, name) in enumerate(people))
    hx = d.get("hexagon", {"cx": 810, "cy": 450, "r": 400})
    import math
    pts = " ".join(f"{hx['cx'] + hx['r'] * math.cos(math.radians(60 * k)):.0f},{hx['cy'] + hx['r'] * math.sin(math.radians(60 * k)) * 0.62:.0f}" for k in range(6))
    body = f"""    <svg id="op-hex" class="clip" data-start="0" data-duration="{dur}" width="1920" height="1080" viewBox="0 0 1920 1080" data-layout-ignore>
      <polygon id="op-hex-line" points="{pts}" />
    </svg>
    <div id="op-row" class="clip" data-start="0" data-duration="{dur}">
{items}
    </div>"""
    hex_at = s["hex_at"]
    script = f"""    gsap.set(".op-p", {{ opacity: 0, y: 60 }});
    const hexLine = document.getElementById("op-hex-line");
    const hexLen = hexLine.getTotalLength();
    gsap.set(hexLine, {{ strokeDasharray: hexLen, strokeDashoffset: hexLen }});
    gsap.set("#op-hex", {{ opacity: 0 }});
    const tl = gsap.timeline({{ paused: true }});
    // 「六角形の館」: 館を六角形の線で囲み、顔が並ぶ前に消す
    tl.to("#op-hex", {{ opacity: 1, duration: 0.15, ease: "none" }}, {r(hex_at + 0.6)});
    tl.to(hexLine, {{ strokeDashoffset: 0, duration: 1.6, ease: "power2.inOut" }}, {r(hex_at + 0.6)});
    tl.to("#op-hex", {{ opacity: 0, duration: 0.3, ease: "power2.in" }}, {r(row_at - 0.1)});
    // 「島にいるのは、五人だけ」: 顔が1人ずつ並ぶ
    tl.fromTo(".op-p", {{ opacity: 0, y: 60 }}, {{ opacity: 1, y: 0, duration: 0.4, ease: "power3.out", stagger: 0.12 }}, {r(row_at + 0.2)});
    tl.to(".op-p", {{ opacity: 0, duration: 0.25, ease: "power2.in" }}, {r(dur - 0.3)});"""
    return scene("opening", [], css, body, script)


# ================================================================ 事件: 時計が変わる
def hook(d, s):
    h = d["hook"]
    dur = s["hook_dur"]
    flip = r(s["flip"] - s["hook"])
    css = f"""    #hk-date {{ position: absolute; left: 160px; top: 250px; font-size: 46px; font-weight: 700; letter-spacing: 0.08em; }}
    .hk-time {{ position: absolute; left: 140px; top: 300px; font-family: "Oswald", sans-serif; font-size: 300px; font-weight: 700; line-height: 1; }}
    #hk-t2 {{ color: {RED}; }}
    #hk-flash {{ position: absolute; inset: 0; background: {RED}; }}
    #hk-photo {{ position: absolute; left: 1180px; top: 170px; width: 580px; }}
    #hk-photo img {{ display: block; width: 580px; height: 580px; object-fit: cover; border: 10px solid {INK}; box-shadow: 0 24px 48px rgba(0, 0, 0, 0.55); }}
    #hk-name {{ margin-top: 28px; font-size: 72px; font-weight: 900; letter-spacing: 0.1em; }}"""
    body = f"""    <div id="hk-flash" class="clip" data-start="0" data-duration="{dur}" data-layout-ignore></div>
    <div id="hk-date" class="clip" data-start="0" data-duration="{dur}" data-var-text="hook_date">{esc(h['date'])}</div>
    <div id="hk-t1" class="hk-time clip" data-start="0" data-duration="{dur}" data-var-text="time_before">{esc(h['time_before'])}</div>
    <div id="hk-t2" class="hk-time clip" data-start="0" data-duration="{dur}" data-var-text="time_after">{esc(h['time_after'])}</div>
    <div id="hk-photo" class="clip" data-start="0" data-duration="{dur}">
      <div id="hk-photo-in">
        <img id="hk-img" src="{esc(h['victim_img'])}" data-var-src="victim_img" alt="" />
        <div id="hk-name" data-var-text="victim_name">{esc(h['victim_name'])}</div>
      </div>
    </div>"""
    script = f"""    gsap.set(["#hk-date", "#hk-t1"], {{ opacity: 0 }});
    gsap.set("#hk-flash", {{ opacity: 0 }});
    gsap.set("#hk-t2", {{ opacity: 0, y: 70 }});
    gsap.set("#hk-photo-in", {{ opacity: 0, y: 80, rotation: -3 }});
    const tl = gsap.timeline({{ paused: true }});
    tl.fromTo(["#hk-date", "#hk-t1"], {{ opacity: 0 }}, {{ opacity: 1, duration: 0.3, ease: "power2.out" }}, 0);
    // {flip} s:「{esc(h.get('flip_word', ''))}」で時刻が変わり、赤く光る
    tl.to("#hk-t1", {{ opacity: 0, y: -70, duration: 0.14, ease: "power2.in" }}, {r(flip - 0.1)});
    tl.fromTo("#hk-t2", {{ opacity: 0, y: 70 }}, {{ opacity: 1, y: 0, duration: 0.3, ease: "back.out(1.6)" }}, {flip});
    tl.fromTo("#hk-flash", {{ opacity: 0 }}, {{ opacity: 0.32, duration: 0.06, ease: "none" }}, {flip});
    tl.to("#hk-flash", {{ opacity: 0, duration: 0.45, ease: "power2.out" }}, {r(flip + 0.06)});
    tl.fromTo("#hk-photo-in", {{ opacity: 0, y: 80, rotation: -3 }}, {{ opacity: 1, y: 0, rotation: -3, duration: 0.45, ease: "power3.out" }}, {r(flip + 0.2)});
    tl.to(["#hk-date", "#hk-t2", "#hk-photo-in"], {{ opacity: 0, duration: 0.25, ease: "power2.in" }}, {r(dur - 0.25)});"""
    variables = [var("hook_date", "日付の行", h["date"]), var("time_before", "直前の時刻", h["time_before"]),
                 var("time_after", "事件の時刻", h["time_after"]), var("victim_img", "被害者の肖像", h["victim_img"]),
                 var("victim_name", "被害者の名前", h["victim_name"])]
    return scene("hook", variables, css, body, script)


# ================================================================ 巻き戻しと証言の時間軸
def minutes(hhmm, after=None):
    h, m = map(int, hhmm.split(":"))
    v = h * 60 + m
    if after is not None and v < after:
        v += 1440
    return v


def axis(d, s):
    ts = d["testimonies"]
    n = len(ts)
    dur = s["axis_dur"]
    mark_x = 1920 * n + 720
    sc = (MARK_SCREEN_X - LEFT) / mark_x
    top = 540 - THREAD_Y * sc
    pins, cards = [], []
    for i, c in enumerate(ts):
        k, base, odd = i + 1, 1920 * i, i % 2 == 1
        px = base + (1200 if odd else 200)
        tx = base + (160 if odd else 800)
        pin = px + 260
        pins.append(pin)
        cards.append(f"""      <div id="ax-c{k}" class="ax-card">
        <div id="ax-c{k}-string" class="ax-string" style="left: {pin - 2}px"></div>
        <div id="ax-c{k}-pin" class="ax-pin" style="left: {pin - 14}px"></div>
        <div id="ax-c{k}-photo" class="ax-photo" style="left: {px}px"><img src="{esc(c['img'])}" data-var-src="t{k}_img" alt="" /></div>
        <div id="ax-c{k}-text" class="ax-text" style="left: {tx}px">
          <div id="ax-c{k}-time" class="ax-time" data-var-text="t{k}_time">{esc(c['time'])}</div>
          <div id="ax-c{k}-name" class="ax-name" data-var-text="t{k}_name">{esc(c['name'])}</div>
          <div id="ax-c{k}-quote" class="ax-quote"><span class="q">「</span><span data-var-text="t{k}_quote">{esc(c['quote'])}</span><span class="q">」</span></div>
          <div id="ax-c{k}-secret" class="ax-secret"><span class="lbl" data-var-text="secret_label">{esc(d.get('secret_label', '秘密'))}</span><span class="bar"></span></div>
        </div>
      </div>""")
    arcs = []
    for i, p in enumerate(pins):
        sx = LEFT + p * sc
        cx, cy = (sx + MARK_SCREEN_X) / 2, 540 - 150 - 45 * (n - 1 - i)
        arcs.append(f'      <path id="ax-arc{i + 1}" class="ax-arc" d="M {sx:.1f} 540 Q {cx:.1f} {cy:.1f} {MARK_SCREEN_X} 540" />')
    # 巻き戻し: 事件の時刻 → 1件目の時刻(分)。日付をまたぐ
    t_first = minutes(ts[0]["time"])
    t_from = minutes(d["hook"]["time_after"], after=t_first)
    c0 = s["cards"][0]
    pull = s["pull"]
    card_js = ",\n      ".join(json.dumps(c) for c in s["cards"])
    css = f"""    #ax-clock {{ position: absolute; left: 140px; top: 300px; font-family: "Oswald", sans-serif; font-size: 300px; font-weight: 700; line-height: 1; color: {INK}; }}
    #ax-track {{ position: absolute; left: 0; top: 0; width: {mark_x + 600}px; height: 1080px; }}
    #ax-thread {{ position: absolute; left: 0; top: {THREAD_Y - 3}px; width: {mark_x}px; height: 6px; background: {RED}; }}
    .ax-card {{ position: absolute; inset: 0; }}
    .ax-string {{ position: absolute; top: 740px; width: 4px; height: {THREAD_Y - 740}px; background: {INK}; }}
    .ax-pin {{ position: absolute; top: {THREAD_Y - 14}px; width: 28px; height: 28px; border-radius: 50%; background: {INK}; border: 6px solid {RED}; }}
    .ax-photo {{ position: absolute; top: 200px; width: 520px; height: 520px; }}
    .ax-photo img {{ display: block; width: 520px; height: 520px; object-fit: cover; border: 10px solid {INK}; box-shadow: 0 24px 48px rgba(0, 0, 0, 0.55); }}
    .ax-text {{ position: absolute; top: 190px; width: 960px; }}
    .ax-time {{ font-family: "Oswald", sans-serif; font-size: 150px; font-weight: 700; line-height: 1; }}
    .ax-name {{ margin-top: 18px; font-size: 72px; font-weight: 900; letter-spacing: 0.06em; }}
    .ax-quote {{ margin-top: 22px; font-size: 50px; font-weight: 700; line-height: 1.5; text-wrap: balance; }}
    .ax-quote .q {{ color: {RED}; }}
    .ax-secret {{ margin-top: 26px; display: flex; align-items: center; gap: 18px; }}
    .ax-secret .lbl {{ font-size: 40px; font-weight: 900; color: {RED}; border: 4px solid {RED}; padding: 2px 14px; }}
    .ax-secret .bar {{ display: block; width: 440px; height: 58px; background: #0b0b0f; box-shadow: 0 0 0 3px rgba(242, 238, 230, 0.15); }}
    #ax-mark {{ position: absolute; left: {mark_x - 40}px; top: {THREAD_Y - 40}px; width: 80px; height: 80px; border-radius: 50%; background: {RED}; }}
    #ax-arcs {{ position: absolute; inset: 0; }}
    .ax-arc {{ fill: none; stroke: {RED}; stroke-width: 6; stroke-linecap: round; }}
    #ax-big {{ position: absolute; right: {1920 - MARK_SCREEN_X - 30}px; top: 110px; text-align: right; color: {RED}; }}
    #ax-big-time {{ font-family: "Oswald", sans-serif; font-size: 200px; font-weight: 700; line-height: 1; text-shadow: 0 0 30px rgba(6, 8, 14, 0.95), 0 0 10px rgba(6, 8, 14, 0.95); }}
    #ax-big-label {{ font-size: 56px; font-weight: 900; color: {INK}; text-shadow: 0 0 18px rgba(6, 8, 14, 0.95); }}"""
    body = f"""    <div id="ax-track" class="clip" data-start="0" data-duration="{dur}" data-layout-allow-overflow data-layout-allow-overlap>
      <div id="ax-thread"></div>
{chr(10).join(cards)}
      <div id="ax-mark"></div>
    </div>
    <svg id="ax-arcs" class="clip" data-start="0" data-duration="{dur}" width="1920" height="1080" viewBox="0 0 1920 1080" data-layout-ignore>
{chr(10).join(arcs)}
    </svg>
    <div id="ax-big" class="clip" data-start="0" data-duration="{dur}">
      <div id="ax-big-time" data-var-text="mark_time">{esc(d['mark_time'])}</div>
      <div id="ax-big-label" data-var-text="mark_label">{esc(d['mark_label'])}</div>
    </div>
    <div id="ax-clock" class="clip" data-start="0" data-duration="{dur}" data-layout-allow-overlap>{esc(d['hook']['time_after'])}</div>"""
    script = f"""    const N = {n};
    const CARDS = [
      {card_js}
    ];
    gsap.set("#ax-track", {{ x: 0, y: 0, scale: 1, transformOrigin: "0 0" }});
    gsap.set("#ax-thread", {{ scaleX: 0, transformOrigin: "0 50%" }});
    gsap.set(["#ax-mark", "#ax-big", "#ax-arcs", "#ax-clock"], {{ opacity: 0 }});
    document.querySelectorAll(".ax-arc").forEach((p) => {{
      const len = p.getTotalLength();
      gsap.set(p, {{ strokeDasharray: len, strokeDashoffset: len }});
    }});
    for (let k = 1; k <= N; k++) {{
      gsap.set(`#ax-c${{k}}-pin`, {{ opacity: 0, y: -70 }});
      gsap.set(`#ax-c${{k}}-string`, {{ scaleY: 0, transformOrigin: "50% 100%" }});
      gsap.set(`#ax-c${{k}}-photo`, {{ clipPath: "inset(0 100% 0 0)" }});
      gsap.set(`#ax-c${{k}}-time`, {{ opacity: 0, y: 40 }});
      gsap.set(`#ax-c${{k}}-name`, {{ opacity: 0, x: 40 }});
      gsap.set(`#ax-c${{k}}-quote`, {{ clipPath: "inset(0 100% 0 0)" }});
      gsap.set(`#ax-c${{k}}-secret`, {{ opacity: 0, scale: 1.5, rotation: -8, transformOrigin: "20% 50%" }});
    }}
    const tl = gsap.timeline({{ paused: true }});
    // 0-{s['rewind']:.1f} s 巻き戻し: 時計が {d['hook']['time_after']} から {ts[0]['time']} まで逆回転し、1枚目の時刻の位置へ縮む
    const clock = document.getElementById("ax-clock");
    const fmt = (m) => {{ m = ((Math.round(m) % 1440) + 1440) % 1440; return String(Math.floor(m / 60)).padStart(2, "0") + ":" + String(m % 60).padStart(2, "0"); }};
    const spin = {{ m: {t_from} }};
    tl.fromTo("#ax-clock", {{ opacity: 0 }}, {{ opacity: 1, duration: 0.15 }}, 0.05);
    tl.fromTo(spin, {{ m: {t_from} }}, {{ m: {t_first}, duration: 2.0, ease: "power2.inOut", onUpdate: () => (clock.textContent = fmt(spin.m)) }}, 0.6);
    tl.fromTo("#ax-clock", {{ x: 0 }}, {{ x: -14, duration: 0.05, ease: "steps(1)", yoyo: true, repeat: 15 }}, 0.6);
    tl.fromTo("#ax-thread", {{ scaleX: 0 }}, {{ scaleX: 1, duration: 1.4, ease: "power2.inOut" }}, 1.6);
    // 時計が1枚目の時刻(左 800 px、上 190 px、150 px)へ縮んで入れ替わる
    tl.to("#ax-clock", {{ x: 660, y: -110, scale: 0.5, transformOrigin: "0 0", duration: 0.6, ease: "power3.inOut" }}, {r(c0['T'] - 0.6)});
    tl.to("#ax-clock", {{ opacity: 0, duration: 0.01 }}, {c0['T']});
    tl.fromTo("#ax-c1-time", {{ opacity: 0, y: 0 }}, {{ opacity: 1, y: 0, duration: 0.01 }}, {c0['T']});
    // 証言: ピン → 肖像 → 名前 → 本人の声に合わせて証言 → 黒塗りの秘密
    CARDS.forEach((c, i) => {{
      const k = i + 1;
      if (i > 0) tl.fromTo("#ax-track", {{ x: -1920 * (i - 1) }}, {{ x: -1920 * i, duration: 0.6, ease: "power3.inOut", immediateRender: false }}, c.T - 0.3);
      tl.fromTo(`#ax-c${{k}}-pin`, {{ opacity: 0, y: -70 }}, {{ opacity: 1, y: 0, duration: 0.3, ease: "back.out(1.6)" }}, c.T + 0.05);
      tl.fromTo(`#ax-c${{k}}-string`, {{ scaleY: 0 }}, {{ scaleY: 1, duration: 0.2, ease: "power2.out" }}, c.T + 0.2);
      tl.fromTo(`#ax-c${{k}}-photo`, {{ clipPath: "inset(0 100% 0 0)" }}, {{ clipPath: "inset(0 0% 0 0)", duration: 0.4, ease: "power3.out" }}, c.T + 0.2);
      if (i > 0) tl.fromTo(`#ax-c${{k}}-time`, {{ opacity: 0, y: 40 }}, {{ opacity: 1, y: 0, duration: 0.3, ease: "power3.out" }}, c.T + 0.3);
      tl.fromTo(`#ax-c${{k}}-name`, {{ opacity: 0, x: 40 }}, {{ opacity: 1, x: 0, duration: 0.3, ease: "power3.out" }}, c.T + 0.4);
      tl.fromTo(`#ax-c${{k}}-quote`, {{ clipPath: "inset(0 100% 0 0)" }}, {{ clipPath: "inset(0 0% 0 0)", duration: Math.max(0.5, (c.vo_end - c.vo) * 0.85), ease: "none" }}, c.vo - 0.05);
      tl.fromTo(`#ax-c${{k}}-secret`, {{ opacity: 0, scale: 1.5, rotation: -8 }}, {{ opacity: 1, scale: 1, rotation: -3, duration: 0.22, ease: "back.out(2)" }}, c.stamp);
    }});
    // {pull} s 集束: 文字を消して引き、糸の全体。弧が事件の時刻に集まる
    tl.to(".ax-text", {{ opacity: 0, duration: 0.25, ease: "power2.in" }}, {r(pull - 0.25)});
    tl.fromTo("#ax-track", {{ x: -1920 * (N - 1), y: 0, scale: 1 }}, {{ x: {LEFT}, y: {top:.1f}, scale: {sc:.4f}, duration: 0.9, ease: "power3.inOut", immediateRender: false }}, {pull});
    tl.to("#ax-mark", {{ opacity: 1, duration: 0.2 }}, {r(pull + 0.7)});
    tl.fromTo("#ax-arcs", {{ opacity: 0 }}, {{ opacity: 1, duration: 0.05 }}, {r(pull + 0.85)});
    document.querySelectorAll(".ax-arc").forEach((p, j) => {{
      tl.to(p, {{ strokeDashoffset: 0, duration: 0.5, ease: "power2.in" }}, {r(pull + 0.9)} + 0.06 * j);
    }});
    tl.fromTo("#ax-big", {{ opacity: 0, scale: 1.15, transformOrigin: "100% 50%" }}, {{ opacity: 1, scale: 1, duration: 0.3, ease: "power4.out" }}, {s['arc_land']});
    tl.to(["#ax-track", "#ax-arcs", "#ax-big"], {{ opacity: 0, duration: 0.25, ease: "power2.in" }}, {r(dur - 0.3)});"""
    variables = [var("mark_time", "終点の時刻", d["mark_time"]), var("mark_label", "終点の説明", d["mark_label"]),
                 var("secret_label", "秘密の札", d.get("secret_label", "秘密"))]
    for i, c in enumerate(ts):
        k = i + 1
        variables += [var(f"t{k}_time", f"証言{k} 時刻", c["time"]), var(f"t{k}_name", f"証言{k} 名前", c["name"]),
                      var(f"t{k}_quote", f"証言{k} 証言", c["quote"]), var(f"t{k}_img", f"証言{k} 肖像", c["img"])]
    return scene("axis", variables, css, body, script)


# ================================================================ 嘘
def lie(d, s):
    l = d["lie"]
    dur, w = s["lie_dur"], s["lie_word"]
    css = f"""    #li-l1 {{ position: absolute; left: 160px; top: 330px; font-size: 96px; font-weight: 900; }}
    #li-l2 {{ position: absolute; left: 160px; top: 480px; font-size: 150px; font-weight: 900; white-space: nowrap; }}
    #li-word {{ display: inline-block; color: {RED}; }}"""
    body = f"""    <div id="li-l1" class="clip" data-start="0" data-duration="{dur}" data-var-text="lie_before">{esc(l['before'])}</div>
    <div id="li-l2" class="clip" data-start="0" data-duration="{dur}"><span id="li-word" data-var-text="lie_word">{esc(l['word'])}</span><span id="li-after" data-var-text="lie_after">{esc(l['after'])}</span></div>"""
    script = f"""    gsap.set("#li-l1", {{ opacity: 0, clipPath: "inset(0 100% 0 0)" }});
    gsap.set("#li-word", {{ opacity: 0, scale: 1.6, transformOrigin: "50% 60%" }});
    gsap.set("#li-after", {{ opacity: 0, clipPath: "inset(0 100% 0 0)" }});
    const tl = gsap.timeline({{ paused: true }});
    tl.fromTo("#li-l1", {{ opacity: 0, clipPath: "inset(0 100% 0 0)" }}, {{ opacity: 1, clipPath: "inset(0 0% 0 0)", duration: 0.5, ease: "power2.out" }}, 0.25);
    // {w} s: 読み上げが「{esc(l['word'])}」に来たところで赤い語が落ちる(低音の一打)
    tl.fromTo("#li-word", {{ opacity: 0, scale: 1.6 }}, {{ opacity: 1, scale: 1, duration: 0.25, ease: "power4.out" }}, {w});
    tl.fromTo("#li-after", {{ opacity: 0, clipPath: "inset(0 100% 0 0)" }}, {{ opacity: 1, clipPath: "inset(0 0% 0 0)", duration: 0.5, ease: "power2.out" }}, {r(w + 0.2)});
    tl.to(["#li-l1", "#li-l2"], {{ opacity: 0, duration: 0.2, ease: "power2.in" }}, {r(dur - 0.22)});"""
    variables = [var("lie_before", "1行目", l["before"]), var("lie_word", "赤くする語", l["word"]),
                 var("lie_after", "2行目の残り", l["after"])]
    return scene("lie", variables, css, body, script)


# ================================================================ タイトル
def title(d, s):
    dur = s["title_dur"]
    css = f"""    #ti-title {{ position: absolute; left: 160px; top: 120px; font-size: 124px; font-weight: 900; letter-spacing: 0.02em; white-space: nowrap; text-shadow: 0 6px 24px rgba(0, 0, 0, 0.6); }}
    #ti-sub {{ position: absolute; left: 168px; top: 290px; font-size: 64px; font-weight: 700; letter-spacing: 0.08em; text-shadow: 0 4px 18px rgba(0, 0, 0, 0.6); }}"""
    body = f"""    <div id="ti-title" class="clip" data-start="0" data-duration="{dur}" data-var-text="title">{esc(d['title'])}</div>
    <div id="ti-sub" class="clip" data-start="0" data-duration="{dur}" data-var-text="subtitle">{esc(d['subtitle'])}</div>"""
    script = f"""    gsap.set("#ti-title", {{ opacity: 0, scale: 1.14, transformOrigin: "0% 50%" }});
    gsap.set("#ti-sub", {{ opacity: 0, clipPath: "inset(0 100% 0 0)" }});
    const tl = gsap.timeline({{ paused: true }});
    // 0.3 s: 稲光と同時にタイトルが判のように落ちる(低音の一打)
    tl.fromTo("#ti-title", {{ opacity: 0, scale: 1.14 }}, {{ opacity: 1, scale: 1, duration: 0.22, ease: "power4.out" }}, 0.3);
    // {s['title_sub']} s: ナレーションが副題を読むところで副題
    tl.fromTo("#ti-sub", {{ opacity: 0, clipPath: "inset(0 100% 0 0)" }}, {{ opacity: 1, clipPath: "inset(0 0% 0 0)", duration: 0.6, ease: "power2.out" }}, {s['title_sub']});
    tl.to(["#ti-title", "#ti-sub"], {{ opacity: 0, duration: 0.2, ease: "power2.in" }}, {r(dur - 0.22)});"""
    return scene("title", [var("title", "タイトル", d["title"]), var("subtitle", "副題", d["subtitle"])], css, body, script)


# ================================================================ エンドカード
def endcard(d, s):
    ts = d["testimonies"]
    dur = s["end_dur"]
    size = 300 if len(ts) <= 4 else 240
    css = f"""    #en-tag {{ position: absolute; left: 160px; top: 170px; font-size: 112px; font-weight: 900; white-space: nowrap; }}
    #en-info {{ position: absolute; left: 164px; top: 340px; font-size: 52px; font-weight: 700; letter-spacing: 0.04em; }}
    #en-info .sep {{ color: {RED}; margin: 0 0.5em; }}
    #en-cast {{ position: absolute; left: 160px; top: 520px; display: flex; gap: 40px; }}
    #en-cast img {{ display: block; width: {size}px; height: {size}px; object-fit: cover; border: 8px solid {INK}; box-shadow: 0 18px 36px rgba(0, 0, 0, 0.55); }}"""
    imgs = "\n".join(f'      <img id="en-c{i + 1}" src="{esc(c["img"])}" data-var-src="cast{i + 1}" alt="" />' for i, c in enumerate(ts))
    body = f"""    <div id="en-tag" class="clip" data-start="0" data-duration="{dur}" data-var-text="tagline">{esc(d['tagline'])}</div>
    <div id="en-info" class="clip" data-start="0" data-duration="{dur}"><span data-var-text="players">{esc(d['players'])}</span><span class="sep">／</span><span data-var-text="playtime">{esc(d['playtime'])}</span><span class="sep">／</span><span data-var-text="setting">{esc(d['setting'])}</span></div>
    <div id="en-cast" class="clip" data-start="0" data-duration="{dur}">
{imgs}
    </div>"""
    script = f"""    gsap.set("#en-tag", {{ opacity: 0, clipPath: "inset(0 100% 0 0)" }});
    gsap.set("#en-info", {{ opacity: 0 }});
    gsap.set("#en-cast img", {{ opacity: 0, clipPath: "inset(100% 0 0 0)" }});
    const tl = gsap.timeline({{ paused: true }});
    tl.fromTo("#en-tag", {{ opacity: 0, clipPath: "inset(0 100% 0 0)" }}, {{ opacity: 1, clipPath: "inset(0 0% 0 0)", duration: 0.6, ease: "power2.out" }}, 0.25);
    tl.fromTo("#en-cast img", {{ opacity: 0, clipPath: "inset(100% 0 0 0)" }}, {{ opacity: 1, clipPath: "inset(0% 0 0 0)", duration: 0.4, ease: "power3.out", stagger: 0.1 }}, 1.0);
    tl.fromTo("#en-info", {{ opacity: 0 }}, {{ opacity: 1, duration: 0.4, ease: "power2.out" }}, 1.4);"""
    variables = [var("tagline", "決め台詞", d["tagline"]), var("players", "人数", d["players"]),
                 var("playtime", "プレイ時間", d["playtime"]), var("setting", "舞台", d["setting"])]
    variables += [var(f"cast{i + 1}", f"容疑者{i + 1}", c["img"]) for i, c in enumerate(ts)]
    return scene("endcard", variables, css, body, script)


# ================================================================ 字幕(ナレーション)
def captions(d, s, V):
    n = d["narration"]
    cues = [(f"open{i + 1}", s["open_lines"][i], t) for i, t in enumerate(n["opening"])]
    cues += [("hook", s["hook_vo"], n["hook"]), ("rewind", s["rewind_vo"], n["rewind"]), ("payoff", s["payoff_vo"], n["payoff"])]
    total = s["total"]
    css = """    .cap {
      position: absolute;
      left: 160px;
      bottom: 110px;
      max-width: 1600px;
      font-size: 46px;
      font-weight: 700;
      line-height: 1.4;
      letter-spacing: 0.04em;
      text-shadow: 0 3px 12px rgba(0, 0, 0, 0.85), 0 0 2px rgba(0, 0, 0, 0.9);
    }"""
    body = "\n".join(
        f'    <div id="cap-{id}" class="cap clip" data-start="{r(t0)}" data-duration="{r(V[id] + 0.35)}">{esc(text)}</div>'
        for id, t0, text in cues)
    script = "\n".join(
        f'    tl.fromTo("#cap-{id}", {{ opacity: 0 }}, {{ opacity: 1, duration: 0.12, ease: "none" }}, {r(t0)});' for id, t0, _ in cues)
    script = "    const tl = gsap.timeline({ paused: true });\n" + script
    return scene("captions", [], css, body, script)


# ================================================================ ルート
def host(cid, start, dur, values, kind="graphics", z=2):
    return f"""      <div
        id="{cid}"
        data-composition-id="{cid}"
        data-composition-src="compositions/{cid}.html"
        data-start="{start}"
        data-duration="{dur}"
        data-track-index="{ {'backdrop': 0, 'captions': 3}.get(cid, 1) }"
        data-track-kind="{kind}"
        data-width="1920"
        data-height="1080"
        style="z-index: {z}"
        data-variable-values='{jattr(values)}'
      ></div>"""


def sfx(id, name, at, track, vol, extra=""):
    """音の山場が画面の動き(at)の1フレーム後に来るように置く"""
    start = max(0, r(at - PEAK[name] + 1 / 30))
    return (f'      <audio id="{id}" class="clip" src="assets/sfx/{name}.mp3" data-start="{start}" '
            f'data-duration="{SFX_LEN[name]}" data-track-index="{track}" data-volume="{vol}"{extra}></audio>')


def voice(id, at, dur, track):
    return (f'      <audio id="vo-{id}" class="clip" src="assets/voice/{id}.wav" data-start="{r(at)}" '
            f'data-duration="{dur}" data-track-index="{track}" data-volume="1"></audio>')


def main():
    d = json.load(open(os.path.join(ROOT, "pv.json")))
    man = os.path.join(ROOT, "assets", "voice", "manifest.json")
    if not os.path.exists(man):
        sys.exit("assets/voice/manifest.json がありません。先に python3 tools/gen_voice.py を実行してください")
    manifest = json.load(open(man))
    n = len(d["testimonies"])
    if not 1 <= n <= 6:
        sys.exit("testimonies は 1〜6 件にしてください")
    need = [f"open{i + 1}" for i in range(len(d["narration"]["opening"]))] + \
           ["hook", "rewind", "payoff", "lie", "title", "end"] + [f"t{i + 1}" for i in range(n)]
    missing = [k for k in need if k not in manifest]
    if missing:
        sys.exit(f"声がありません: {missing}。python3 tools/gen_voice.py を実行してください")
    V = {k: manifest[k]["duration"] for k in need}
    s = schedule(d, V)

    write("compositions/backdrop.html", backdrop(d, s))
    write("compositions/opening.html", opening(d, s))
    write("compositions/hook.html", hook(d, s))
    write("compositions/axis.html", axis(d, s))
    write("compositions/lie.html", lie(d, s))
    write("compositions/title.html", title(d, s))
    write("compositions/endcard.html", endcard(d, s))
    write("compositions/captions.html", captions(d, s, V))

    h, l = d["hook"], d["lie"]
    hosts = [
        host("backdrop", 0, s["total"], {"key_visual": d["key_visual"]}, z=1),
        host("opening", 0, s["hook"], {}),
        host("hook", s["hook"], s["hook_dur"], {"hook_date": h["date"], "time_before": h["time_before"], "time_after": h["time_after"],
                                                "victim_img": h["victim_img"], "victim_name": h["victim_name"]}),
        host("axis", s["axis"], s["axis_dur"], {"mark_time": d["mark_time"], "mark_label": d["mark_label"],
                                                "secret_label": d.get("secret_label", "秘密"),
                                                **{f"t{i + 1}_{k}": c[k] for i, c in enumerate(d["testimonies"]) for k in ("time", "name", "quote", "img")}}),
        host("lie", s["lie"], s["lie_dur"], {"lie_before": l["before"], "lie_word": l["word"], "lie_after": l["after"]}),
        host("title", s["title"], s["title_dur"], {"title": d["title"], "subtitle": d["subtitle"]}),
        host("endcard", s["end"], s["end_dur"], {"tagline": d["tagline"], "players": d["players"], "playtime": d["playtime"],
                                                 "setting": d["setting"], **{f"cast{i + 1}": c["img"] for i, c in enumerate(d["testimonies"])}}),
        host("captions", 0, s["total"], {}, kind="captions", z=3),
    ]
    a = s["axis"]
    audio = []
    # 声
    for i, t0 in enumerate(s["open_lines"]):
        audio.append(voice(f"open{i + 1}", t0, V[f"open{i + 1}"], 30))
    audio += [voice("hook", s["hook_vo"], V["hook"], 30), voice("rewind", s["rewind_vo"], V["rewind"], 30),
              voice("payoff", s["payoff_vo"], V["payoff"], 30), voice("lie", s["lie_vo"], V["lie"], 30),
              voice("title", s["title_vo"], V["title"], 30), voice("end", s["end_vo"], V["end"], 30)]
    for i, c in enumerate(s["cards"]):
        audio.append(voice(f"t{i + 1}", a + c["vo"], V[f"t{i + 1}"], 31))
    # 効果音
    for j, f in enumerate(s["flashes"]):
        audio.append(sfx(f"sfx-thunder{j + 1}", "impact-bass-1", f, 10 + j % 2, 0.24))
    audio.append(sfx("sfx-flip", "impact-bass-1", s["flip"], 12, 0.3))
    audio.append(sfx("sfx-rewind", "glitch-1", a + 1.4, 13, 0.22))
    for i, c in enumerate(s["cards"]):
        if i > 0:
            audio.append(sfx(f"sfx-move{i + 1}", "whoosh-short", a + c["T"], 14, [0.42, 0.36, 0.4][i % 3]))
        audio.append(sfx(f"sfx-stamp{i + 1}", "pop", a + c["stamp"] + 0.05, 15, 0.5))
    audio.append(sfx("sfx-riser", "riser", a + s["arc_land"], 16, 0.25))
    audio.append(sfx("sfx-lie", "impact-bass-1", s["lie"] + s["lie_word"], 12, 0.26))
    if d.get("bgm"):
        b = d["bgm"]
        audio.append(f'      <audio id="bgm" class="clip" src="{esc(b["src"])}" data-start="0" data-duration="{s["total"]}" '
                     f'data-media-start="{b.get("offset", 0)}" data-playback-rate="{b.get("rate", 1)}" data-track-index="20" '
                     f'data-volume="{b.get("volume", 0.4)}" data-fade-in="0.3" data-fade-out="2"></audio>')

    index = f"""<!doctype html>
<html lang="ja" data-resolution="landscape">
  <head>
    <meta charset="UTF-8" />
    <meta name="viewport" content="width=1920, height=1080" />
    <script src="https://cdn.jsdelivr.net/npm/gsap@3.15.0/dist/gsap.min.js"></script>
    <style>
      * {{ margin: 0; padding: 0; box-sizing: border-box; }}
      html, body {{ margin: 0; width: 1920px; height: 1080px; overflow: hidden; background: {NIGHT}; }}
      #root {{ width: 100%; height: 100%; position: relative; }}
    </style>
  </head>
  <body>
    <!-- tools/build.py が pv.json と assets/voice/manifest.json から作る。直接編集しない(README.md) -->
    <div id="root" data-composition-id="main" data-start="0" data-duration="{s['total']}" data-width="1920" data-height="1080">
{chr(10).join(hosts)}
{chr(10).join(audio)}
    </div>
    <script>
      window.__timelines["main"] = gsap.timeline({{ paused: true }});
    </script>
  </body>
</html>
"""
    write("index.html", index)
    for old in ("compositions/question.html",):
        if os.path.exists(os.path.join(ROOT, old)):
            os.remove(os.path.join(ROOT, old))
    print(f"built: {n} testimonies, {s['total']} s  (opening 0, hook {s['hook']}, axis {s['axis']}, "
          f"lie {s['lie']}, title {s['title']}, end {s['end']})")


if __name__ == "__main__":
    main()
