package scan_test

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/kotonara-tech/kototech-line-notification/backend/internal/application/scan"
	"github.com/kotonara-tech/kototech-line-notification/backend/internal/domain/notice"
	"github.com/kotonara-tech/kototech-line-notification/backend/internal/domain/program"
)

var jst = time.FixedZone("JST", 9*60*60)

const (
	line  = program.DestinationLINE
	slack = program.DestinationSlack
)

type fakeClock struct{ now time.Time }

func (c fakeClock) Now() time.Time { return c.now }

type fakeRepo struct {
	programs []*program.Program
	listErr  error
	saveErr  map[program.ID]error
	saved    []program.ID
	savedTo  []program.Destination
}

func (r *fakeRepo) ListAll(context.Context) ([]*program.Program, error) {
	return r.programs, r.listErr
}

func (r *fakeRepo) Save(_ context.Context, p *program.Program, d program.Destination) error {
	if err := r.saveErr[p.ID()]; err != nil {
		return err
	}
	r.saved = append(r.saved, p.ID())
	r.savedTo = append(r.savedTo, d)
	return nil
}

type fakeNotifier struct {
	sent []notice.Notice
	fail map[string]error // プログラム名 → エラー
}

func (n *fakeNotifier) Notify(_ context.Context, msg notice.Notice) error {
	if err := n.fail[msg.Program.Name()]; err != nil {
		return err
	}
	n.sent = append(n.sent, msg)
	return nil
}

var now = time.Date(2026, 11, 3, 15, 0, 0, 0, jst)

func prog(t *testing.T, name string, startOffset time.Duration, mutate func(*program.Params)) *program.Program {
	t.Helper()
	p := program.Params{Name: name, StartAt: now.Add(startOffset), NotifyEnabled: true, Destinations: []program.Destination{line, slack}}
	if mutate != nil {
		mutate(&p)
	}
	got, err := program.New(p)
	if err != nil {
		t.Fatal(err)
	}
	return got
}

func newUseCase(repo *fakeRepo, n *fakeNotifier) *scan.UseCase {
	lead, _ := program.NewLeadTime(10)
	return &scan.UseCase{Programs: repo, Targets: []scan.Target{{Destination: line, Notifier: n}}, Clock: fakeClock{now}, Lead: lead}
}

func TestExecute_NotifiesDueProgramsAndSaves(t *testing.T) {
	due := prog(t, "対象", 5*time.Minute, nil)
	later := prog(t, "まだ先", 30*time.Minute, nil)
	started := prog(t, "開始済み", -time.Minute, nil)
	done := time.Now()
	notified := prog(t, "通知済み", 5*time.Minute, func(p *program.Params) { p.NotifiedAt = map[program.Destination]time.Time{line: done} })
	disabled := prog(t, "通知なし", 5*time.Minute, func(p *program.Params) { p.NotifyEnabled = false })

	repo := &fakeRepo{programs: []*program.Program{later, started, notified, disabled, due}}
	n := &fakeNotifier{}

	if err := newUseCase(repo, n).Execute(context.Background()); err != nil {
		t.Fatalf("Execute: %v", err)
	}
	if len(n.sent) != 1 || n.sent[0].Program.Name() != "対象" {
		t.Fatalf("通知されたのは「対象」だけのはず: %+v", n.sent)
	}
	if len(repo.saved) != 1 || repo.saved[0] != due.ID() {
		t.Errorf("保存されたのは「対象」だけのはず: %v", repo.saved)
	}
	if at, ok := due.NotifiedAt(line); !ok || !at.Equal(now) {
		t.Errorf("通知済みの時刻が記録されていない: %v, %v", at, ok)
	}
}

func TestExecute_NoDuplicateOnSecondRun(t *testing.T) {
	p := prog(t, "対象", 5*time.Minute, nil)
	repo := &fakeRepo{programs: []*program.Program{p}}
	n := &fakeNotifier{}
	uc := newUseCase(repo, n)

	for i := 0; i < 2; i++ {
		if err := uc.Execute(context.Background()); err != nil {
			t.Fatal(err)
		}
	}
	if len(n.sent) != 1 {
		t.Errorf("2 回実行しても通知は 1 回のはず: %d", len(n.sent))
	}
}

func TestExecute_OneFailureDoesNotStopOthers(t *testing.T) {
	bad := prog(t, "失敗する", 3*time.Minute, nil)
	good := prog(t, "成功する", 6*time.Minute, nil)
	sendErr := errors.New("LINE が 500 を返した")

	repo := &fakeRepo{programs: []*program.Program{good, bad}}
	n := &fakeNotifier{fail: map[string]error{"失敗する": sendErr}}

	err := newUseCase(repo, n).Execute(context.Background())
	if !errors.Is(err, sendErr) {
		t.Fatalf("送信の失敗が返るはず: %v", err)
	}
	if len(n.sent) != 1 || n.sent[0].Program.Name() != "成功する" {
		t.Errorf("成功する方は通知されるはず: %+v", n.sent)
	}
	if bad.IsNotified(line) {
		t.Error("送信に失敗したものは通知済みにしない(次回に再試行する)")
	}
}

func TestExecute_SaveFailureIsReported(t *testing.T) {
	p := prog(t, "対象", 5*time.Minute, nil)
	saveErr := errors.New("Sheets が 503 を返した")
	repo := &fakeRepo{programs: []*program.Program{p}, saveErr: map[program.ID]error{p.ID(): saveErr}}

	err := newUseCase(repo, &fakeNotifier{}).Execute(context.Background())
	if !errors.Is(err, saveErr) {
		t.Errorf("保存の失敗が返るはず: %v", err)
	}
}

func TestExecute_ListFailure(t *testing.T) {
	listErr := errors.New("権限がない")
	err := newUseCase(&fakeRepo{listErr: listErr}, &fakeNotifier{}).Execute(context.Background())
	if !errors.Is(err, listErr) {
		t.Errorf("取得の失敗が返るはず: %v", err)
	}
}

func TestExecute_StopsOnCancelledContext(t *testing.T) {
	p := prog(t, "対象", 5*time.Minute, nil)
	n := &fakeNotifier{}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	err := newUseCase(&fakeRepo{programs: []*program.Program{p}}, n).Execute(ctx)
	if !errors.Is(err, context.Canceled) {
		t.Errorf("キャンセルが返るはず: %v", err)
	}
	if len(n.sent) != 0 {
		t.Error("キャンセル後は送信しない")
	}
}

func withSlack(uc *scan.UseCase, n *fakeNotifier) *scan.UseCase {
	uc.Targets = append(uc.Targets, scan.Target{Destination: slack, Notifier: n})
	return uc
}

func TestExecute_SendsToAllTargets(t *testing.T) {
	p := prog(t, "対象", 5*time.Minute, nil)
	repo := &fakeRepo{programs: []*program.Program{p}}
	toLINE, toSlack := &fakeNotifier{}, &fakeNotifier{}

	if err := withSlack(newUseCase(repo, toLINE), toSlack).Execute(t.Context()); err != nil {
		t.Fatal(err)
	}
	if len(toLINE.sent) != 1 || len(toSlack.sent) != 1 {
		t.Errorf("両方に 1 回ずつ送るはず: LINE %d, Slack %d", len(toLINE.sent), len(toSlack.sent))
	}
	if !slices.Equal(repo.savedTo, []program.Destination{line, slack}) {
		t.Errorf("配信先ごとに保存するはず: %v", repo.savedTo)
	}
}

// 片方が失敗しても、もう片方には届く。次の実行では、失敗した配信先だけに送り直す。
func TestExecute_OneTargetFailureIsRetriedAlone(t *testing.T) {
	for _, failing := range []program.Destination{line, slack} {
		t.Run(string(failing), func(t *testing.T) {
			p := prog(t, "対象", 5*time.Minute, nil)
			repo := &fakeRepo{programs: []*program.Program{p}}
			sendErr := errors.New("送信先が 500 を返した")
			notifiers := map[program.Destination]*fakeNotifier{line: {}, slack: {}}
			notifiers[failing].fail = map[string]error{"対象": sendErr}
			uc := withSlack(newUseCase(repo, notifiers[line]), notifiers[slack])

			if err := uc.Execute(t.Context()); !errors.Is(err, sendErr) {
				t.Fatalf("送信の失敗が返るはず: %v", err)
			}
			for d, n := range notifiers {
				want := 1
				if d == failing {
					want = 0
				}
				if len(n.sent) != want || p.IsNotified(d) != (want == 1) {
					t.Errorf("1 回目: %s は %d 回のはず: %d 回, 通知済み %v", d, want, len(n.sent), p.IsNotified(d))
				}
			}

			notifiers[failing].fail = nil
			if err := uc.Execute(t.Context()); err != nil {
				t.Fatal(err)
			}
			for d, n := range notifiers {
				if len(n.sent) != 1 {
					t.Errorf("2 回目のあと: %s は合計 1 回のはず: %d 回", d, len(n.sent))
				}
			}
		})
	}
}

func TestExecute_SendsOnlyToDestinationsOfEachProgram(t *testing.T) {
	to := func(ds ...program.Destination) func(*program.Params) {
		return func(p *program.Params) { p.Destinations = ds }
	}
	repo := &fakeRepo{programs: []*program.Program{
		prog(t, "両方", 2*time.Minute, to(line, slack)),
		prog(t, "LINE だけ", 3*time.Minute, to(line)),
		prog(t, "Slack だけ", 4*time.Minute, to(slack)),
		prog(t, "なし", 5*time.Minute, to()),
	}}
	toLINE, toSlack := &fakeNotifier{}, &fakeNotifier{}
	if err := withSlack(newUseCase(repo, toLINE), toSlack).Execute(t.Context()); err != nil {
		t.Fatal(err)
	}
	names := func(n *fakeNotifier) (out []string) {
		for _, m := range n.sent {
			out = append(out, m.Program.Name())
		}
		return out
	}
	if got := names(toLINE); !slices.Equal(got, []string{"両方", "LINE だけ"}) {
		t.Errorf("LINE = %v", got)
	}
	if got := names(toSlack); !slices.Equal(got, []string{"両方", "Slack だけ"}) {
		t.Errorf("Slack = %v", got)
	}
}

type fakeImages struct {
	imported map[string]string // 元の URL → 取り込んだ URL
	prepared []string
}

func (f *fakeImages) Prepare(_ context.Context, src string) error {
	f.prepared = append(f.prepared, src)
	return nil
}

func (f *fakeImages) URL(_ context.Context, src string) (string, error) { return f.imported[src], nil }

func TestExecute_ImageIsImportedOneOrFallback(t *testing.T) {
	const fallback, detail = "https://fallback.example/f.png", "https://example.com/event"
	withImage := func(u string) func(*program.Params) { return func(p *program.Params) { p.HeroImage = u } }
	repo := &fakeRepo{programs: []*program.Program{
		prog(t, "取り込み済み", 2*time.Minute, withImage("https://src.example/a.png")),
		prog(t, "未取り込み", 3*time.Minute, withImage("https://evil.example/b.png")),
		prog(t, "画像なし", 4*time.Minute, nil),
		prog(t, "明日", 20*time.Hour, withImage("https://src.example/c.png")),
		prog(t, "あさって以降", 48*time.Hour, withImage("https://src.example/d.png")),
	}}
	images := &fakeImages{imported: map[string]string{
		"https://src.example/a.png": "https://storage.googleapis.com/b/hero/a.jpg",
		fallback:                    "https://storage.googleapis.com/b/hero/f.jpg",
	}}
	n := &fakeNotifier{}
	uc := newUseCase(repo, n)
	uc.Images, uc.FallbackImageURL, uc.DetailURL = images, fallback, detail
	if err := uc.Execute(t.Context()); err != nil {
		t.Fatal(err)
	}

	got := map[string]string{}
	for _, m := range n.sent {
		got[m.Program.Name()] = m.HeroImageURL
		if m.DetailURL != detail {
			t.Errorf("詳細のリンク = %q", m.DetailURL)
		}
	}
	want := map[string]string{
		"取り込み済み": "https://storage.googleapis.com/b/hero/a.jpg",
		"未取り込み":  "https://storage.googleapis.com/b/hero/f.jpg", // 工程表の URL は、そのまま送らない
		"画像なし":   "https://storage.googleapis.com/b/hero/f.jpg",
	}
	for k, v := range want {
		if got[k] != v {
			t.Errorf("%s の画像 = %q, want %q", k, got[k], v)
		}
	}
	wantPrepared := []string{fallback, "https://src.example/a.png", "https://evil.example/b.png", "https://src.example/c.png"}
	if !slices.Equal(images.prepared, wantPrepared) {
		t.Errorf("前もって取り込むのは、既定の画像と、24 時間以内の画像のはず: %v", images.prepared)
	}
}

func TestExecute_WithoutImageStoreUsesFallback(t *testing.T) {
	p := prog(t, "対象", 5*time.Minute, func(p *program.Params) { p.HeroImage = "https://evil.example/b.png" })
	n := &fakeNotifier{}
	uc := newUseCase(&fakeRepo{programs: []*program.Program{p}}, n)
	uc.FallbackImageURL = "https://fallback.example/f.png"
	if err := uc.Execute(t.Context()); err != nil {
		t.Fatal(err)
	}
	if len(n.sent) != 1 || n.sent[0].HeroImageURL != "https://fallback.example/f.png" {
		t.Errorf("取り込みがなければ、既定の画像のはず: %+v", n.sent)
	}
}
