package slack_test

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/kotonara-tech/kototech-line-notification/backend/internal/domain/notice"
	"github.com/kotonara-tech/kototech-line-notification/backend/internal/domain/program"
	"github.com/kotonara-tech/kototech-line-notification/backend/internal/infrastructure/slack"
)

const token = "dummy-bot-token"

func sampleNotice(t *testing.T) notice.Notice {
	t.Helper()
	p, err := program.New(program.Params{
		EventName: "テスト", Name: "基調講演", Location: "ホール", NotifyEnabled: true,
		StartAt: time.Date(2026, 11, 3, 15, 30, 0, 0, time.FixedZone("JST", 9*60*60)),
	})
	if err != nil {
		t.Fatal(err)
	}
	return notice.NewStartingSoon(p)
}

func notify(t *testing.T, h http.HandlerFunc) error {
	t.Helper()
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	return slack.NewNotifier(slack.Config{BotToken: token, ChannelID: "C0123456789", BaseURL: srv.URL}).Notify(t.Context(), sampleNotice(t))
}

func TestNotify_PostsMessage(t *testing.T) {
	calls := 0
	err := notify(t, func(w http.ResponseWriter, r *http.Request) {
		calls++
		if r.Method != http.MethodPost || r.URL.Path != "/chat.postMessage" {
			t.Errorf("%s %s", r.Method, r.URL.Path)
		}
		if got := r.Header.Get("Authorization"); got != "Bearer "+token {
			t.Errorf("Authorization = %q", got)
		}
		var body map[string]any
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Error(err)
		}
		want := "【テスト】\nまもなく開始します\n基調講演\n開始時刻: 15:30\n場所: ホール"
		if body["channel"] != "C0123456789" || body["text"] != want || body["mrkdwn"] != false {
			t.Errorf("body = %v", body)
		}
		_, _ = io.WriteString(w, `{"ok":true}`)
	})
	if err != nil || calls != 1 {
		t.Errorf("1 回送って成功するはず: %v, %d 回", err, calls)
	}
}

func TestNotify_Errors(t *testing.T) {
	tests := []struct {
		name, body string
		status     int
		want       string
	}{
		{"200 でも ok が false なら失敗", `{"ok":false,"error":"not_in_channel"}`, http.StatusOK, "Bot をチャンネルに招待する"},
		{"知らないエラー", `{"ok":false,"error":"something_new"}`, http.StatusOK, "something_new"},
		{"レート制限", `rate limited`, http.StatusTooManyRequests, "429"},
		{"JSON でない応答", `<html>`, http.StatusOK, "解析"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := notify(t, func(w http.ResponseWriter, _ *http.Request) {
				w.WriteHeader(tt.status)
				_, _ = io.WriteString(w, tt.body)
			})
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("err = %v, want %q を含む", err, tt.want)
			}
			if strings.Contains(err.Error(), token) {
				t.Error("エラーにトークンが含まれている")
			}
		})
	}
}
