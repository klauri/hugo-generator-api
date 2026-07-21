package build

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

// Result is the outcome of a Hugo CLI build.
type Result struct {
	ExitCode int    `json:"exit_code"`
	Stdout   string `json:"stdout"`
	Stderr   string `json:"stderr"`
	Public   string `json:"public_dir"`
	Duration string `json:"duration"`
}

// HugoBinary returns the hugo executable name or path (HUGO_BINARY overrides).
func HugoBinary() string {
	if b := strings.TrimSpace(os.Getenv("HUGO_BINARY")); b != "" {
		return b
	}
	return "hugo"
}

// Available reports whether the Hugo binary can be resolved on PATH.
func Available() bool {
	_, err := exec.LookPath(HugoBinary())
	return err == nil
}

// RunHugo executes `hugo` in siteRoot, writing output to siteRoot/public.
func RunHugo(ctx context.Context, siteRoot string) (*Result, error) {
	siteRoot = filepath.Clean(siteRoot)
	if siteRoot == "" || siteRoot == "." {
		return nil, fmt.Errorf("site root is required")
	}
	info, err := os.Stat(siteRoot)
	if err != nil {
		return nil, fmt.Errorf("site root: %w", err)
	}
	if !info.IsDir() {
		return nil, fmt.Errorf("site root is not a directory")
	}

	bin := HugoBinary()
	if _, err := exec.LookPath(bin); err != nil {
		return nil, fmt.Errorf("hugo not found (%q): %w — install Hugo or set HUGO_BINARY", bin, err)
	}

	public := filepath.Join(siteRoot, "public")
	cmd := exec.CommandContext(ctx, bin, "--destination", "public")
	cmd.Dir = siteRoot
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr

	start := time.Now()
	err = cmd.Run()
	dur := time.Since(start).Round(time.Millisecond)

	res := &Result{
		Stdout:   stdout.String(),
		Stderr:   stderr.String(),
		Public:   public,
		Duration: dur.String(),
	}
	if err != nil {
		if ee, ok := err.(*exec.ExitError); ok {
			res.ExitCode = ee.ExitCode()
			return res, fmt.Errorf("hugo exited %d: %s", res.ExitCode, strings.TrimSpace(stderr.String()))
		}
		return res, err
	}
	res.ExitCode = 0
	return res, nil
}
