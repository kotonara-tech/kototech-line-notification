//go:build integration

package sheets_test

import (
	"os"
	"testing"
	"time"

	"github.com/kotonara-tech/kototech-line-notification/backend/internal/domain/program"
	"github.com/kotonara-tech/kototech-line-notification/backend/internal/infrastructure/sheets"
)

// 実際のスプレッドシートを読めることと、工程表の形式が読めることを確認する。
// 読み取りだけで、書き込みはしない。dev 環境のスプレッドシートに対してのみ実行すること。
//
// 必要なもの:
//   - SPREADSHEET_ID: dev の工程表のスプレッドシート ID
//   - SHEET_NAME(任意): シート名。省略すると「工程表」
//   - SLACK_CHANNEL_ID(任意): 設定すると、Slack の通知済みの列も必須として読む(Slack へは送らない)
//   - IMPERSONATE_SERVICE_ACCOUNT(任意): 借りて読むサービスアカウント。CI では、本番の Job と同じ
//     「実行用サービスアカウント」を指定する(実行用アカウントへの共有漏れも、このテストで検知できる)。
//     空なら、Application Default Credentials の主体として読む
//     (例: gcloud auth application-default login --scopes=https://www.googleapis.com/auth/spreadsheets,https://www.googleapis.com/auth/cloud-platform)
func TestIntegration_ListAll(t *testing.T) {
	id := os.Getenv("SPREADSHEET_ID")
	if id == "" {
		t.Skip("SPREADSHEET_ID が未設定")
	}
	sheetName := os.Getenv("SHEET_NAME")
	if sheetName == "" {
		sheetName = "工程表"
	}
	jst, err := time.LoadLocation("Asia/Tokyo")
	if err != nil {
		t.Fatal(err)
	}

	// Slack を使う環境では、Slack の通知済みの列があることも確かめる(デプロイの前に、列の作り忘れに気づくため)
	destinations := []program.Destination{program.DestinationLINE}
	if os.Getenv("SLACK_CHANNEL_ID") != "" {
		destinations = append(destinations, program.DestinationSlack)
	}

	repo, err := sheets.New(t.Context(), sheets.Config{
		SpreadsheetID:             id,
		SheetName:                 sheetName,
		Location:                  jst,
		Destinations:              destinations,
		ImpersonateServiceAccount: os.Getenv("IMPERSONATE_SERVICE_ACCOUNT"),
	})
	if err != nil {
		t.Fatal(err)
	}
	programs, err := repo.ListAll(t.Context())
	if err != nil {
		t.Fatalf("工程表を読めない: %v", err)
	}
	t.Logf("読めたプログラム: %d 件", len(programs))
	for _, p := range programs {
		t.Logf("  %s  %s  (場所: %s / LINE 通知済み: %v / Slack 通知済み: %v)", p.StartAt().Format("2006-01-02 15:04"), p.Name(), p.Location(), p.IsNotified(program.DestinationLINE), p.IsNotified(program.DestinationSlack))
	}
}
