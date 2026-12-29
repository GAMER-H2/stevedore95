package agents

import (
	"os"
	"testing"
)

func TestChatEmojis(t *testing.T) {
	for _, name := range chatEmojis {
		if _, err := os.Stat("../../web/src/apps/messages/emojis/" + name + ".gif"); err != nil {
			t.Error(err)
		}
	}
}
