package template

import (
	"errors"
	"testing"

	"github.com/kotonara-tech/kototech-line-notification/backend/internal/domain/notice"
)

func TestRender_Errors(t *testing.T) {
	if _, err := Render(notice.Notice{Kind: "no-such-kind"}); !errors.Is(err, ErrUnknownKind) {
		t.Errorf("未知の種類は ErrUnknownKind のはず: %v", err)
	}
	if _, err := Render(notice.Notice{Kind: notice.KindStartingSoon}); err == nil {
		t.Error("元のプログラムがなければ、エラーのはず")
	}
}
