package template

import (
	"testing"

	"github.com/kotonara-tech/kototech-line-notification/backend/internal/catalogtest"
	"github.com/kotonara-tech/kototech-line-notification/backend/internal/domain/notice"
)

// テンプレートと、出力するメッセージが、docs/catalog と一致する。
func TestMatchesCatalog(t *testing.T) {
	catalogtest.Run(t, "line",
		map[notice.Kind]string{notice.KindStartingSoon: startingSoonFlex},
		func(n notice.Notice) (any, error) { return Render(n) })
}
