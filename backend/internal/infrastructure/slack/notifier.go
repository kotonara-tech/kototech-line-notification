// Package slack は、Slack の Web API(chat.postMessage)で通知を送る。
package slack

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/kotonara-tech/kototech-line-notification/backend/internal/application/port"
	"github.com/kotonara-tech/kototech-line-notification/backend/internal/domain/notice"
	"github.com/kotonara-tech/kototech-line-notification/backend/internal/infrastructure/slack/template"
)

const (
	defaultBaseURL = "https://slack.com/api"
	httpTimeout    = 15 * time.Second
)

// Config は Notifier の設定。
type Config struct {
	// BotToken は Bot User OAuth Token(xoxb-)。期限切れと更新がない、Token Rotation が無効のものを使う。
	BotToken string
	// ChannelID は送信先のチャンネル ID。Bot を、先にチャンネルへ参加させておく。
	ChannelID string
	// BaseURL は API のベース URL。空なら本番の URL。テストで差し替える。
	BaseURL string
	// Transport は実際の通信を行う RoundTripper。nil なら標準のものを使う。
	Transport http.RoundTripper
}

// Notifier は、Slack の 1 つのチャンネルへ通知を送る。
type Notifier struct {
	client    *http.Client
	baseURL   string
	token     string
	channelID string
}

var _ port.Notifier = (*Notifier)(nil)

// NewNotifier は Notifier を作る。
func NewNotifier(cfg Config) *Notifier {
	baseURL := strings.TrimRight(cfg.BaseURL, "/")
	if baseURL == "" {
		baseURL = defaultBaseURL
	}
	return &Notifier{
		client:    &http.Client{Transport: cfg.Transport, Timeout: httpTimeout},
		baseURL:   baseURL,
		token:     cfg.BotToken,
		channelID: cfg.ChannelID,
	}
}

type postMessageRequest struct {
	Channel string `json:"channel"`
	template.Message
}

// hints は、運用で起きやすい失敗の、直し方。
var hints = map[string]string{
	"not_in_channel":    "Bot をチャンネルに招待する",
	"channel_not_found": "チャンネル ID を確認する。非公開チャンネルなら、Bot を招待する",
	"invalid_auth":      "Bot Token を確認する",
	"missing_scope":     "アプリに chat:write を足して、再インストールする",
	"token_expired":     "Token Rotation が無効の Bot Token を使う",
}

// Notify は、通知をチャンネルへ投稿する。
// Slack には、LINE のリトライキーのような重複の判定がないため、呼び出し側が通知済みを記録して、二重に送らない。
func (n *Notifier) Notify(ctx context.Context, msg notice.Notice) error {
	message, err := template.Render(msg)
	if err != nil {
		return fmt.Errorf("通知の文面の作成: %w", err)
	}
	body, err := json.Marshal(postMessageRequest{Channel: n.channelID, Message: message})
	if err != nil {
		return fmt.Errorf("リクエストの作成: %w", err)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, n.baseURL+"/chat.postMessage", bytes.NewReader(body))
	if err != nil {
		return fmt.Errorf("リクエストの作成: %w", err)
	}
	req.Header.Set("Content-Type", "application/json; charset=utf-8")
	req.Header.Set("Authorization", "Bearer "+n.token)

	resp, err := n.client.Do(req)
	if err != nil {
		return fmt.Errorf("chat.postMessage の送信: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode != http.StatusOK {
		snippet, _ := io.ReadAll(io.LimitReader(resp.Body, 300))
		return fmt.Errorf("chat.postMessage に失敗: status %d: %s", resp.StatusCode, strings.TrimSpace(string(snippet)))
	}
	// Slack は、失敗でも 200 を返し、本文の ok と error で結果を伝える
	var result struct {
		OK    bool   `json:"ok"`
		Error string `json:"error"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&result); err != nil {
		return fmt.Errorf("chat.postMessage のレスポンスの解析: %w", err)
	}
	if !result.OK {
		if hint := hints[result.Error]; hint != "" {
			return fmt.Errorf("chat.postMessage に失敗: %s(%s)", result.Error, hint)
		}
		return fmt.Errorf("chat.postMessage に失敗: %s", result.Error)
	}
	return nil
}
