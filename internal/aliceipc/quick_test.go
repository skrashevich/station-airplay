package aliceipc

import (
	"context"
	"io"
	"log"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestQuickSpotterCommands(t *testing.T) {
	prefix := "[1771:1804] [2026-12-03 21:47:38.032] [sdk] [info] [command_spotter_capability.cpp:309] Command phrase spotted: "
	for phrase, want := range map[string]string{"дальше": "next", "назад": "previous", "следующий": "next", "продолжи": "resume", "играй": "resume", "тише": "", "громче": "", "стоп": "", "хватит": "", "пауза": "", "не играй": "", "дальше и выключи свет": ""} {
		if got := quickAction(prefix + phrase); got != want {
			t.Errorf("%q: %q, want %q", phrase, got, want)
		}
	}
	for _, line := range []string{"Command phrase spotted: дальше", prefix + "дальше\n", "unrelated " + prefix + "дальше"} {
		if quickAction(line) != "" {
			t.Fatal("accepted foreign record")
		}
	}
}

func TestQuickLogFollowsNewRecordsAndStops(t *testing.T) {
	path := filepath.Join(t.TempDir(), "maind.log")
	prefix := "[1771:1804] [2026-12-03 21:47:38.032] [sdk] [info] [command_spotter_capability.cpp:309] Command phrase spotted: "
	if err := os.WriteFile(path, []byte(prefix+"дальше\n"), 0600); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	calls := make(chan string, 4)
	done := make(chan error, 1)
	go func() {
		done <- RunQuick(ctx, path, log.New(io.Discard, "", 0), func() bool { return true }, func(_ context.Context, a string) error { calls <- a; return nil })
	}()
	// Let tail open the file and pass one polling interval: existing records
	// must not be replayed as commands at startup.
	select {
	case a := <-calls:
		t.Fatalf("replayed existing command: %s", a)
	case <-time.After(1200 * time.Millisecond):
	}
	f, err := os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0600)
	if err != nil {
		t.Fatal(err)
	}
	_, err = f.WriteString(prefix + "пауза\n" + prefix + "назад\n")
	f.Close()
	if err != nil {
		t.Fatal(err)
	}
	select {
	case a := <-calls:
		if a != "previous" {
			t.Fatalf("got %s", a)
		}
	case <-time.After(4 * time.Second):
		t.Fatal("new command not received")
	}
	cancel()
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("log follower failed to stop")
	}
}
