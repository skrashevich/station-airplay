package aliceipc

import (
	"bufio"
	"context"
	"fmt"
	"log"
	"os/exec"
	"regexp"
	"strings"
	"time"
)

// Mini 2 logs local spotter hits that are filtered out before AliceState IPC.
// Match only that component's complete records, never arbitrary log messages.
var quickRecord = regexp.MustCompile(`^\[[0-9]+:[0-9]+\] \[[0-9-]+ [0-9:.]+\] \[sdk\] \[info\] \[command_spotter_capability\.cpp:[0-9]+\] Command phrase spotted: ([^\r\n]+)$`)

func quickAction(line string) string {
	match := quickRecord.FindStringSubmatch(line)
	if match == nil {
		return ""
	}
	_, action := command(strings.TrimSpace(match[1]))
	switch action {
	case "next", "previous", "resume":
		return action
	}
	// Pause/stop and volume already have native IPC routes; never duplicate them.
	return ""
}

// RunQuick observes only future records. tail -F follows firmware log rotation;
// it does not read microphone data or execute any text received from the log.
func RunQuick(ctx context.Context, path string, logger *log.Logger, connected func() bool, control func(context.Context, string) error) error {
	if logger == nil {
		logger = log.Default()
	}
	for ctx.Err() == nil {
		err := followQuick(ctx, path, logger, connected, control)
		if ctx.Err() != nil {
			return nil
		}
		logger.Printf("alice_quick_reconnect error_type=%T", err)
		select {
		case <-ctx.Done():
			return nil
		case <-time.After(time.Second):
		}
	}
	return nil
}
func followQuick(ctx context.Context, path string, logger *log.Logger, connected func() bool, control func(context.Context, string) error) error {
	cmd := exec.CommandContext(ctx, "tail", "-n", "0", "-F", path)
	cmd.WaitDelay = time.Second
	pipe, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	if err = cmd.Start(); err != nil {
		return err
	}
	defer func() { _ = cmd.Process.Kill(); _ = cmd.Wait() }()
	logger.Print("alice_quick_listening")
	scanner := bufio.NewScanner(pipe)
	for scanner.Scan() {
		action := quickAction(scanner.Text())
		if action == "" || ctx.Err() != nil || !connected() {
			continue
		}
		callCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
		err := control(callCtx, action)
		cancel()
		if err != nil {
			logger.Printf("alice_quick_failed action=%s error_type=%T", action, err)
		} else {
			logger.Printf("alice_quick_sent action=%s", action)
		}
	}
	if err := scanner.Err(); err != nil {
		return err
	}
	return fmt.Errorf("quick command log stream closed")
}
