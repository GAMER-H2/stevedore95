package server

import (
	"net"
	"testing"
)

func TestAppAddress(t *testing.T) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	_, port, _ := net.SplitHostPort(l.Addr().String())
	inside := "127.0.0.1:" + port
	for ip, want := range map[string]string{"": inside, "127.0.0.1": inside, "127.0.0.2": inside, "::1": inside} {
		if got := appAddress(ip, port); got != want {
			t.Errorf("%q: %s", ip, got)
		}
	}
	l.Close()
	if got := appAddress("127.0.0.2", port); got != "127.0.0.2:"+port {
		t.Error("an app that is off has another address:", got)
	}
}
