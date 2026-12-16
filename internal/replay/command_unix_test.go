//go:build !sim && unix

package replay

import (
	"bufio"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestCommandKillsChildProcessesOnCancellation(t *testing.T) {
	if _, err := os.Stat("/bin/sh"); err != nil {
		t.Skip("shell is not available")
	}
	marker := filepath.Join(t.TempDir(), "child-ran")
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	cmd := newCommand(ctx, "sh", "-c", `(sleep 1; touch "$1") & echo $!; wait`, "sh", marker)
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	line, err := bufio.NewReader(stdout).ReadString('\n')
	if err != nil {
		t.Fatal(err)
	}
	if strings.TrimSpace(line) == "" {
		t.Fatal("shell did not report the child process id")
	}
	_ = stdout.Close()
	cancel()
	started := time.Now()
	if err := cmd.Wait(); err != nil && ctx.Err() == nil {
		t.Fatal(err)
	}
	if elapsed := time.Since(started); elapsed > 2*time.Second {
		t.Fatalf("cancelled command cleanup took %s", elapsed)
	}
	time.Sleep(1200 * time.Millisecond)
	if _, err := os.Stat(marker); !os.IsNotExist(err) {
		t.Fatalf("child process survived cancellation: %v", err)
	}
}
