package notify

import (
	"bufio"
	"context"
	"net"
	"strings"
	"testing"

	"github.com/GAMER-H2/stevedore95/internal/store"
)

func TestEmail(t *testing.T) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	mail := make(chan string, 1)
	go func() {
		c, err := l.Accept()
		if err != nil {
			return
		}
		defer c.Close()
		r := bufio.NewReader(c)
		say := func(s string) { c.Write([]byte(s + "\r\n")) }
		say("220 test")
		all, data := "", false
		for {
			line, err := r.ReadString('\n')
			if err != nil {
				return
			}
			all += line
			switch {
			case data && line == ".\r\n":
				data = false
				say("250 ok")
			case data:
			case strings.HasPrefix(line, "DATA"):
				data = true
				say("354 go")
			case strings.HasPrefix(line, "QUIT"):
				say("221 bye")
				mail <- all
				return
			default:
				say("250 ok")
			}
		}
	}()
	n := store.Notify{SMTPHost: "127.0.0.1", SMTPPort: l.Addr().(*net.TCPAddr).Port, From: "Server <s@example.com>", To: "me@example.com"}
	if err := Check(n); err != nil {
		t.Fatal(err)
	}
	if err := Send(context.Background(), n, "home", "Disk failing: Zoë", "line one\nline two", true); err != nil {
		t.Fatal(err)
	}
	got := <-mail
	for _, want := range []string{"MAIL FROM:<s@example.com>", "RCPT TO:<me@example.com>", "Subject: =?utf-8?q?", "line one\r\nline two\r\n"} {
		if !strings.Contains(got, want) {
			t.Errorf("no %q in\n%s", want, got)
		}
	}
	// Nothing in an alert may start a new header.
	if strings.Count(got, "Subject:") != 1 {
		t.Error(got)
	}
}
