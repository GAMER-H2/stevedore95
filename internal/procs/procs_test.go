package procs

import (
	"context"
	"os"
	"os/exec"
	"testing"
)

func TestListAndEnd(t *testing.T) {
	cmd := exec.Command("sleep", "60")
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer cmd.Process.Kill()
	list, err := (&Lister{}).List(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range list {
		if int(p.PID) != cmd.Process.Pid {
			continue
		}
		if p.Command != "sleep 60" || p.Kernel {
			t.Fatalf("%+v", p)
		}
		if End(context.Background(), p.PID, p.Started+5000, false) == nil {
			t.Fatal("ended a process with the wrong start time")
		}
		if err := End(context.Background(), p.PID, p.Started, false); err != nil {
			t.Fatal(err)
		}
		cmd.Wait()
		return
	}
	t.Fatal("sleep isn't listed")
}

func TestEndProtectsTheServer(t *testing.T) {
	for _, pid := range []int32{0, 1, int32(os.Getpid())} {
		if End(context.Background(), pid, 0, true) == nil {
			t.Error(pid)
		}
	}
}
