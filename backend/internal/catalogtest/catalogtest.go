// Package catalogtest は、通知の文面の正本(docs/catalog)と、Go のテンプレートが一致することを確かめる、テスト用の部品。
// 配信先ごとの template パッケージのテストから呼ぶ。バイナリには含まれない。
package catalogtest

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/kotonara-tech/kototech-line-notification/backend/internal/domain/notice"
	"github.com/kotonara-tech/kototech-line-notification/backend/internal/domain/program"
)

// example は、examples.json の 1 件。工程表の値と、配信先ごとに送るメッセージ。
type example struct {
	Name    string `json:"name"`
	Program struct {
		EventName string    `json:"eventName"`
		Name      string    `json:"name"`
		Location  string    `json:"location"`
		StartAt   time.Time `json:"startAt"`
	} `json:"program"`
	HeroImageURL string                     `json:"heroImageURL"`
	DetailURL    string                     `json:"detailURL"`
	Messages     map[string]json.RawMessage `json:"messages"`
}

func catalogDir(t *testing.T) string {
	t.Helper()
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("ソースの場所が分からない")
	}
	return filepath.Join(filepath.Dir(file), "..", "..", "..", "docs", "catalog")
}

// Run は、すべての通知の種類について、配信先 destination のテンプレートと例が、catalog と一致するかを確かめる。
// templates は Go 側のテンプレートの文字列、render は通知からメッセージを作る関数。
func Run(t *testing.T, destination string, templates map[notice.Kind]string, render func(notice.Notice) (any, error)) {
	t.Helper()
	for _, kind := range notice.AllKinds {
		t.Run(string(kind), func(t *testing.T) {
			dir := filepath.Join(catalogDir(t), string(kind))

			want, err := os.ReadFile(filepath.Join(dir, destination+".tmpl"))
			if err != nil {
				t.Fatalf("catalog にテンプレートがない: %v", err)
			}
			if got := templates[kind]; got != strings.TrimSuffix(string(want), "\n") {
				t.Errorf("Go のテンプレートが catalog と違う\nGo:\n%s\n\ncatalog:\n%s", got, want)
			}

			raw, err := os.ReadFile(filepath.Join(dir, "examples.json"))
			if err != nil {
				t.Fatalf("catalog に例がない: %v", err)
			}
			var examples []example
			if err := json.Unmarshal(raw, &examples); err != nil {
				t.Fatalf("examples.json を読めない: %v", err)
			}
			if len(examples) == 0 {
				t.Fatal("examples.json に例が 1 件もない")
			}
			for _, ex := range examples {
				t.Run(ex.Name, func(t *testing.T) { checkExample(t, kind, destination, ex, render) })
			}
		})
	}
}

func checkExample(t *testing.T, kind notice.Kind, destination string, ex example, render func(notice.Notice) (any, error)) {
	t.Helper()
	p, err := program.New(program.Params{
		EventName: ex.Program.EventName, Name: ex.Program.Name, Location: ex.Program.Location,
		StartAt: ex.Program.StartAt, NotifyEnabled: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	msg, err := render(notice.Notice{Key: "catalog", Kind: kind, Program: p, HeroImageURL: ex.HeroImageURL, DetailURL: ex.DetailURL})
	if err != nil {
		t.Fatal(err)
	}
	got, err := json.Marshal(msg)
	if err != nil {
		t.Fatal(err)
	}
	want, ok := ex.Messages[destination]
	if !ok {
		t.Fatalf("examples.json に %s のメッセージがない", destination)
	}
	// キーの順序や空白の違いは無視して、JSON の中身で比べる
	var g, w any
	if err := json.Unmarshal(got, &g); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(want, &w); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(g, w) {
		t.Errorf("出力が catalog の例と違う\nGo:      %s\ncatalog: %s", got, want)
	}
}
