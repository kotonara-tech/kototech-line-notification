"""project-overview.md から PPTX を作り、図・画面・QR コードを差し込む。

    python build.py <slide-template のリポジトリ> <出力 PPTX>

1. slide-template の scripts/build_kotonara_theme_pptx.py で、md を PPTX にする(テンプレートの検証も通す)
2. 次の枚の本文の枠を消し、同じ場所に画像を置く(md には仮の 1 行を書いておく)
   - 「全体の構成」: architecture.png(make_architecture.py で描く)
   - 「LINE と Slack を並行導入した理由」: reasons.png(make_reasons.py で描く)
   - 「タスク管理とリリースノート」: projects.png と release-notes.png を、見出しつきで左右に並べる
   - 「自己紹介」: 右側に profile.png(丸く切り抜いた写真)を置く(本文の枠は消さない)
3. 表紙に、LINE と Slack の QR コード(qr-line.png / qr-slack.png)を置く

画像はスライドに直接置くため、テンプレートの検証の「スライドに画像がない」には当てはまらない
(この検証は、ロゴをレイアウトに置くためのもの)。そのため、差し込みは検証のあとに行う。
"""

import os
import subprocess
import sys

from PIL import Image
from pptx import Presentation
from pptx.enum.text import PP_ALIGN
from pptx.util import Emu, Inches, Pt

TEMPLATE, OUT = sys.argv[1], sys.argv[2]
HERE = os.path.dirname(os.path.abspath(__file__))
MD = os.path.join(HERE, "project-overview.md")

subprocess.run([sys.executable, os.path.join(TEMPLATE, "scripts", "build_kotonara_theme_pptx.py"),
                MD, "-o", OUT], check=True, cwd=TEMPLATE)

prs = Presentation(OUT)


def take_body(title):
    """タイトルが title の枚を 1 枚だけ探し、本文の枠を消して、その枚と枠の位置を返す。"""
    found = [s for s in prs.slides if s.shapes.title.text_frame.text == title]
    if len(found) != 1:
        sys.exit(f"「{title}」の枚が 1 枚ではない: {len(found)}")
    slide = found[0]
    body = slide.placeholders[1]
    box = (body.left, body.top, body.width, body.height)
    body._element.getparent().remove(body._element)
    return slide, box


def text(slide, x, y, w, h, value, size, align=PP_ALIGN.CENTER):
    p = slide.shapes.add_textbox(x, y, w, h).text_frame.paragraphs[0]
    p.alignment = align
    run = p.add_run()
    run.text = value
    run.font.size = Pt(size)
    run.font.bold = True


# 本文の枠と同じ大きさの図
for title, name in [("全体の構成", "architecture.png"), ("LINE と Slack を並行導入した理由", "reasons.png")]:
    slide, (left, top, width, height) = take_body(title)
    slide.shapes.add_picture(os.path.join(HERE, name), left, top, width=width, height=height)

# 画面を 2 つ、見出しつきで左右に並べる(高さをそろえ、枠の中で中央に寄せる)
slide, (left, top, width, height) = take_body("タスク管理とリリースノート")
shots = [("projects.png", "GitHub Projects: Issue をボードで管理"),
         ("release-notes.png", "リリースノート: リリースごとに必ず作成")]
CAPTION = Emu(Inches(0.45))
GAP = Emu(Inches(0.35))
pic_h = height - CAPTION
ratios = []
for name, _ in shots:
    with Image.open(os.path.join(HERE, name)) as im:
        ratios.append(im.width / im.height)
widths = [int(pic_h * r) for r in ratios]
over = sum(widths) + GAP - width
if over > 0:  # 横に入らなければ、高さを縮める
    pic_h = int(pic_h * (width - GAP) / sum(widths))
    widths = [int(pic_h * r) for r in ratios]
x = left + (width - sum(widths) - GAP) // 2
for (name, caption), w in zip(shots, widths):
    text(slide, x, top, w, CAPTION, caption, 14)
    slide.shapes.add_picture(os.path.join(HERE, name), x, top + CAPTION, width=w, height=pic_h)
    x += w + GAP

# 自己紹介の枚の右側に、丸く切り抜いた写真(profile.png)を置く。箇条書きは左側だけに収まる長さにしてある
found = [s for s in prs.slides if s.shapes.title.text_frame.text.startswith("自己紹介")]
if len(found) != 1:
    sys.exit(f"「自己紹介」の枚が 1 枚ではない: {len(found)}")
body = found[0].placeholders[1]
PHOTO = Emu(Inches(2.6))
found[0].shapes.add_picture(os.path.join(HERE, "profile.png"),
                            body.left + body.width - PHOTO, body.top, width=PHOTO, height=PHOTO)

# 表紙の右側に、LINE と Slack の QR コードを並べる(本文の枠の右端にそろえ、下の帯にかからない高さにする)
cover = prs.slides[0]
QR = Emu(Inches(1.55))
QR_GAP = Emu(Inches(0.45))
right = cover.placeholders[0].left + cover.placeholders[0].width
qr_top = Emu(3800000)
for i, (name, label) in enumerate(reversed([("qr-line.png", "LINE 公式アカウント"), ("qr-slack.png", "Slack")])):
    x = right - QR * (i + 1) - QR_GAP * i
    text(cover, x - Inches(0.2), qr_top - Inches(0.42), QR + Inches(0.4), Inches(0.38), label, 14)
    cover.shapes.add_picture(os.path.join(HERE, name), x, qr_top, width=QR, height=QR)

prs.save(OUT)
print(f"図・画面・QR コードを差し込みました: {OUT}")
