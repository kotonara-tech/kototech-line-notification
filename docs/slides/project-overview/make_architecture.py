"""スライド用の構成図(architecture.png)を描く。

    python3 make_architecture.py <アイコンのディレクトリ> <出力 PNG>

Google Cloud の構成図の描き方に合わせる。
- 枠(ゾーン)は外から Google Cloud → Project → Region の順に入れ子にする
- 製品は、アイコンと名前を並べたカードで表す
- Google Cloud の外のもの(スプレッドシート・LINE・Slack・GitHub・人)は、枠の外に置く
- 線は縦と横だけ(斜めの線は使わない)

- Google Cloud のアイコンは docs/infra/icons/ の公式のもの
- Google スプレッドシート・LINE・Slack・GitHub のアイコンは、Wikimedia Commons の SVG を PNG にしたもの
  (Google_Sheets_2020_Logo / LINE_logo / Slack_icon_2019 / Octicons-mark-github)
- フォントは Windows の游ゴシック(WSL から /mnt/c/Windows/Fonts を読む)
- 大きさは、スライドの本文の枠(10668610 x 4114800 EMU)と同じ縦横比にしてある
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

GC_FILL = "#F1F3F4"
PROJECT_FILL = "#FFFFFF"
PROJECT_BORDER = "#9AA0A6"
REGION_FILL = "#E8F0FE"
REGION_BORDER = "#8AB4F8"
CARD_BORDER = "#DADCE0"

img = Image.new("RGB", (W, H), "white")
d = ImageDraw.Draw(img)


def f(size, bold=False):
    return ImageFont.truetype(FONT_B if bold else FONT_R, size)


def text_w(text, font):
    l, _, r, _ = d.textbbox((0, 0), text, font=font)
    return r - l


def zone(x1, y1, x2, y2, label, fill, border=None, label_color=TEXT):
    d.rounded_rectangle((x1, y1, x2, y2), radius=14, fill=fill, outline=border, width=3 if border else 0)
    d.text((x1 + 22, y1 + 14), label, font=f(30, True), fill=label_color)


def card(x1, y1, x2, y2, icon, title, sub=None, accent=None):
    d.rounded_rectangle((x1, y1, x2, y2), radius=12, fill="white",
                        outline=accent or CARD_BORDER, width=5 if accent else 3)
    im = Image.open(os.path.join(ICONS, icon)).convert("RGBA")
    im.thumbnail((64, 64), Image.LANCZOS)
    cy = (y1 + y2) // 2
    img.paste(im, (x1 + 20 + (64 - im.width) // 2, cy - im.height // 2), im)
    tx, avail = x1 + 100, x2 - x1 - 112
    size = 32
    while text_w(title, f(size, True)) > avail and size > 22:
        size -= 1
    if sub:
        d.text((tx, cy - 42), title, font=f(size, True), fill=TEXT)
        d.text((tx, cy + 4), sub, font=f(26), fill=SUB)
    else:
        d.text((tx, cy - 22), title, font=f(size, True), fill=TEXT)


def person_card(x1, y1, x2, y2, title, sub):
    d.rounded_rectangle((x1, y1, x2, y2), radius=12, fill="white", outline=CARD_BORDER, width=3)
    cx, cy = x1 + 52, (y1 + y2) // 2
    d.ellipse((cx - 16, cy - 30, cx + 16, cy + 2), fill=SUB)
    d.chord((cx - 28, cy + 6, cx + 28, cy + 58), 180, 360, fill=SUB)
    d.text((x1 + 100, cy - 42), title, font=f(32, True), fill=TEXT)
    d.text((x1 + 100, cy + 4), sub, font=f(26), fill=SUB)


def head(x, y, direction):
    L, S = 24, 13
    pts = {"right": [(x, y), (x - L, y - S), (x - L, y + S)],
           "left": [(x, y), (x + L, y - S), (x + L, y + S)],
           "up": [(x, y), (x - S, y + L), (x + S, y + L)],
           "down": [(x, y), (x - S, y - L), (x + S, y - L)]}[direction]
    d.polygon(pts, fill=LINE)


def direction(p, q):
    if p[0] == q[0]:
        return "down" if q[1] > p[1] else "up"
    return "right" if q[0] > p[0] else "left"


def path(points, start_head=False, end_head=True):
    """縦と横の線だけでつなぐ。隣り合う点は、x か y のどちらかが同じでなければならない。"""
    for p, q in zip(points, points[1:]):
        assert p[0] == q[0] or p[1] == q[1], f"斜めの線になる: {p} -> {q}"
        d.line((p, q), fill=LINE, width=5)
    for p in points[1:-1]:
        d.ellipse((p[0] - 2, p[1] - 2, p[0] + 2, p[1] + 2), fill=LINE)
    if end_head:
        head(*points[-1], direction(points[-2], points[-1]))
    if start_head:
        head(*points[0], direction(points[1], points[0]))


def label(x, y, text, anchor="mm"):
    font = f(28, True)
    l, t, r, b = d.textbbox((x, y), text, font=font, anchor=anchor)
    d.rectangle((l - 8, t - 5, r + 8, b + 5), fill="white")
    d.text((x, y), text, font=font, fill=GREEN, anchor=anchor)


# ================================================================ 枠
# Google Cloud
GC = (440, 10, 2160, 800)
zone(*GC, "Google Cloud", GC_FILL)

# Project(prod。後ろに dev を重ねて、同じ構成が 2 つあることを表す)
PR = (470, 70, 2110, 720)
DEV = 36
d.rounded_rectangle((PR[0] + DEV, PR[1] + DEV, PR[2] + DEV, PR[3] + DEV), radius=14,
                    fill=PROJECT_FILL, outline=PROJECT_BORDER, width=3)
d.text((PR[2] + DEV - 22, PR[3] + DEV // 2), "Project: kototech-line-dev(開発・同じ構成)",
       font=f(26, True), fill=SUB, anchor="rm")
zone(*PR, "Project: kototech-line-prod(本番)", PROJECT_FILL, PROJECT_BORDER)

# Region
RG = (500, 130, 1790, 700)
zone(*RG, "Region: asia-northeast1(東京)", REGION_FILL, REGION_BORDER, label_color="#1967D2")


# ================================================================ カード
CH = 110
R1 = 240                      # 1 段目の上端
R2 = 560                      # 2 段目の上端
JOB = (960, R1, 1310, R1 + CH)
card(*JOB, "cloud_run.png", "Cloud Run Job", "Go・判定と送信", accent="#4285F4")
SCH = (960, R2, 1310, R2 + CH)
card(*SCH, "cloud_scheduler.png", "Cloud Scheduler", "5 分ごと")
AR = (540, R2, 890, R2 + CH)
card(*AR, "artifact_registry.png", "Artifact Registry", "コンテナイメージ")
GCS = (1410, R2, 1760, R2 + CH)
card(*GCS, "cloud_storage.png", "Cloud Storage", "ポスターの画像")
SM = (1815, R1, 2105, R1 + CH)
card(*SM, "secret_manager.png", "Secret Manager", "グローバル")

# 外側
SHEET = (20, R1, 410, R1 + CH)
card(*SHEET, "Google_Sheets_2020_Logo.png", "スプレッドシート", "工程表(タイムテーブル)")
OPR = (20, R2, 410, R2 + CH)
person_card(*OPR, "運営", "工程表を編集する")
GH = (940, 880, 1330, 880 + 100)
card(*GH, "Octicons-mark-github.png", "GitHub Actions", "Terraform・デプロイ")
LINE_C = (2200, 60, 2590, 60 + CH)
card(*LINE_C, "LINE_logo.png", "LINE", "友だち全員へ配信")
SLACK_C = (2200, 330, 2590, 330 + CH)
card(*SLACK_C, "Slack_icon_2019.png", "Slack", "チャンネルへ投稿")


def mid_y(c):
    return (c[1] + c[3]) // 2


def mid_x(c):
    return (c[0] + c[2]) // 2


# ================================================================ 線
# 運営 → スプレッドシート
path([(mid_x(OPR), OPR[1]), (mid_x(OPR), SHEET[3])])
label(mid_x(OPR) + 12, (OPR[1] + SHEET[3]) // 2, "編集", anchor="lm")

# スプレッドシート ⇄ Cloud Run Job
y = mid_y(JOB) - 20
path([(SHEET[2], y), (JOB[0], y)], start_head=True)
label(740, y - 40, "読む・通知済みを書く")

# Cloud Scheduler → Cloud Run Job
path([(mid_x(SCH), SCH[1]), (mid_x(SCH), JOB[3])])
label(mid_x(SCH) + 14, (SCH[1] + JOB[3]) // 2, "5 分ごとに起動", anchor="lm")

# Artifact Registry → Cloud Run Job(イメージ)
y2 = mid_y(JOB) + 30
path([(mid_x(AR), AR[1]), (mid_x(AR), y2), (JOB[0], y2)])
label(mid_x(AR) + 14, (AR[1] + y2) // 2 + 30, "イメージ", anchor="lm")

# Cloud Run Job → Secret Manager(読む)
path([(JOB[2], mid_y(JOB) - 20), (SM[0], mid_y(JOB) - 20)], start_head=True, end_head=False)
label((JOB[2] + SM[0]) // 2 + 160, mid_y(JOB) - 60, "秘密を読む")

# Cloud Run Job → Cloud Storage(画像を取り込む)
x3 = mid_x(GCS)
path([(JOB[2], mid_y(JOB) + 30), (x3, mid_y(JOB) + 30), (x3, GCS[1])])
label(x3 + 14, (mid_y(JOB) + 30 + GCS[1]) // 2 + 20, "画像を取り込む", anchor="lm")

# Cloud Run Job → LINE / Slack
BUS = 2175
top = mid_y(LINE_C)
ty = 200
path([(mid_x(JOB), JOB[1]), (mid_x(JOB), ty), (BUS, ty), (BUS, top), (LINE_C[0], top)])
path([(BUS, ty), (BUS, mid_y(SLACK_C)), (SLACK_C[0], mid_y(SLACK_C))])
label(1560, ty - 34, "通知を送る(Messaging API / chat.postMessage)")

# GitHub Actions → Google Cloud(構築・デプロイ)
path([(mid_x(GH), GH[1]), (mid_x(GH), GC[3])])
label(mid_x(GH) + 20, (GH[1] + GC[3]) // 2, "構築・デプロイ(OIDC・鍵ファイルなし)", anchor="lm")

img.save(OUT)
print(OUT)
