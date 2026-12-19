"""スライド用の「LINE と Slack を並行導入した理由」の図(reasons.png)を描く。

    python3 make_reasons.py <アイコンのディレクトリ> <出力 PNG>

左に「LINE だけ」の場合の危うさ、右に「LINE + Slack」にして得たことを並べる。線は縦と横だけ。
アイコンとフォントは make_architecture.py と同じ。大きさは、スライドの本文の枠と同じ縦横比。
"""

import os
import sys

from PIL import Image, ImageDraw, ImageFont

ICONS, OUT = sys.argv[1], sys.argv[2]
FONT_R = "/mnt/c/Windows/Fonts/YuGothM.ttc"
FONT_B = "/mnt/c/Windows/Fonts/YuGothB.ttc"

W, H = 2600, 1003
TEXT = "#202124"
SUB = "#5F6368"
LINE = "#5F6368"
GREEN = "#4D9622"
RED = "#D93025"
CARD_BORDER = "#DADCE0"

img = Image.new("RGB", (W, H), "white")
d = ImageDraw.Draw(img)


def f(size, bold=False):
    return ImageFont.truetype(FONT_B if bold else FONT_R, size)


def card(x1, y1, x2, y2, icon, title):
    d.rounded_rectangle((x1, y1, x2, y2), radius=12, fill="white", outline=CARD_BORDER, width=3)
    im = Image.open(os.path.join(ICONS, icon)).convert("RGBA")
    im.thumbnail((64, 64), Image.LANCZOS)
    cy = (y1 + y2) // 2
    img.paste(im, (x1 + 18 + (64 - im.width) // 2, cy - im.height // 2), im)
    d.text((x1 + 98, cy), title, font=f(34, True), fill=TEXT, anchor="lm")


def head(x, y):
    d.polygon([(x, y), (x - 24, y - 13), (x - 24, y + 13)], fill=LINE)


def hline(x1, x2, y, arrow=True):
    d.line((x1, y, x2, y), fill=LINE, width=5)
    if arrow:
        head(x2, y)


def vline(x, y1, y2):
    d.line((x, y1, x, y2), fill=LINE, width=5)


def mark_x(cx, cy, r=22):
    d.ellipse((cx - r, cy - r, cx + r, cy + r), fill=RED)
    k = r * 0.45
    d.line((cx - k, cy - k, cx + k, cy + k), fill="white", width=6)
    d.line((cx - k, cy + k, cx + k, cy - k), fill="white", width=6)


def mark_check(cx, cy, r=22):
    d.ellipse((cx - r, cy - r, cx + r, cy + r), fill=GREEN)
    d.line((cx - 11, cy + 1, cx - 3, cy + 10, cx + 12, cy - 9), fill="white", width=6, joint="curve")


def panel(x1, x2, title, color, fill):
    d.rounded_rectangle((x1, 10, x2, 990), radius=18, fill=fill, outline=color, width=4)
    d.rounded_rectangle((x1, 10, x2, 100), radius=18, fill=color)
    d.rectangle((x1, 70, x2, 100), fill=color)
    d.text(((x1 + x2) // 2, 55), title, font=f(42, True), fill="white", anchor="mm")


def items(x, y, rows, mark):
    for i, (main, sub) in enumerate(rows):
        yy = y + i * 128
        mark(x + 22, yy + 22)
        d.text((x + 66, yy), main, font=f(38, True), fill=TEXT)
        d.text((x + 66, yy + 52), sub, font=f(28), fill=SUB)


# ================================================================ 左: LINE だけ
LX1, LX2 = 20, 1250
panel(LX1, LX2, "LINE だけの場合", "#80868B", "#F8F9FA")
BOT_L = (90, 170, 470, 270)
card(*BOT_L, "cloud_run.png", "通知 Bot")
LINE_L = (800, 170, 1180, 270)
card(*LINE_L, "LINE_logo.png", "LINE")
hline(BOT_L[2], LINE_L[0], 220)
d.text((635, 300), "経路が 1 つだけ", font=f(30, True), fill=RED, anchor="mm")

items(90, 410, [
    ("LINE が止まると、誰にも届かない", "障害やトークン・設定のミスで、通知が全部止まる"),
    ("送れる通数に上限がある", "無料プランは月の上限があり、broadcast は友だちの人数分を使う"),
    ("友だち追加をした人にしか届かない", "追加していない参加者・運営には届かない"),
    ("誤配信は全員に届き、取り消せない", "broadcast は友だち全員へ一斉に届く"),
], mark_x)

# ================================================================ 中: 矢印
cx = (LX2 + 1350) // 2
d.polygon([(cx - 30, 470), (cx + 34, 520), (cx - 30, 570)], fill=GREEN)

# ================================================================ 右: LINE + Slack
RX1, RX2 = 1350, 2580
panel(RX1, RX2, "LINE と Slack を並行導入", GREEN, "#F2F8EC")
BOT_R = (1420, 170, 1800, 270)
card(*BOT_R, "cloud_run.png", "通知 Bot")
LINE_R = (2130, 130, 2510, 220)
SLACK_R = (2130, 250, 2510, 340)
card(*LINE_R, "LINE_logo.png", "LINE")
card(*SLACK_R, "Slack_icon_2019.png", "Slack")
BUS = 1990
hline(BOT_R[2], BUS, 220, arrow=False)
vline(BUS, 175, 295)
hline(BUS, LINE_R[0], 175)
hline(BUS, SLACK_R[0], 295)
d.text((1900, 365), "同じ通知を両方へ(1:n)", font=f(30, True), fill=GREEN, anchor="mm")

items(1420, 410, [
    ("片方が止まっても、もう片方で届く", "1 つの配信先の失敗で、ほかの配信先への送信を止めない"),
    ("ふだんの連絡の場にも届く", "参加者・運営がいつも見ている Slack に流れる"),
    ("失敗した配信先にだけ送り直す", "通知済みを配信先ごとに記録し、二重に送らない"),
    ("行ごとに送り先を選べる", "工程表の「配信先」列で、LINE・Slack を指定する"),
], mark_check)

img.save(OUT)
print(OUT)
