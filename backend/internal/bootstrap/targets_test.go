package bootstrap

import (
	"testing"

	"github.com/kotonara-tech/kototech-line-notification/backend/internal/config"
	"github.com/kotonara-tech/kototech-line-notification/backend/internal/domain/program"
)

func TestNewTargets(t *testing.T) {
	if got := newTargets(config.Config{}, nil); len(got) != 1 || got[0].Destination != program.DestinationLINE {
		t.Errorf("Slack の設定がなければ、LINE だけのはず: %+v", got)
	}
	got := newTargets(config.Config{SlackChannelID: "C0123456789", SlackBotToken: "dummy"}, nil)
	if len(got) != 2 || got[1].Destination != program.DestinationSlack {
		t.Errorf("LINE と Slack のはず: %+v", got)
	}
}
