// Package server_test exercises run.sh, the companion stack's launcher. It has
// no Go source of its own; the script is the thing under test.
package server_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
)

// stack builds a sandbox for run.sh: stub go, bun and whisper binaries on PATH
// that record what ran, so the launcher's ordering and cleanup can be observed
// without a GPU, a model or a compiler.
type stack struct {
	t       *testing.T
	dir     string
	markers string
}

func newStack(t *testing.T) *stack {
	t.Helper()
	dir := t.TempDir()
	s := &stack{t: t, dir: dir, markers: filepath.Join(dir, "markers")}
	if err := os.MkdirAll(s.markers, 0o755); err != nil {
		t.Fatal(err)
	}
	// bun serves two roles: reading the soul's voice_ref, then running the
	// orchestrator. The orchestrator stub blocks so the script stays up.
	s.stub("bun", `
if [ "$1" = "-e" ]; then echo "/voices/test.wav"; exit 0; fi
touch "$MARKERS/bun-run"
sleep 30
`)
	// Run the real launcher in a temporary project. Its build stub must create
	// the TTS executable too, so this test cannot launch the user's real server.
	script, err := os.ReadFile("run.sh")
	if err != nil {
		t.Fatal(err)
	}
	serverDir := filepath.Join(dir, "server")
	if err := os.Mkdir(serverDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(serverDir, "run.sh"), script, 0o755); err != nil {
		t.Fatal(err)
	}
	// The launcher fetches Rhubarb when it is missing; the real script in the
	// sandbox keeps that path honest while the curl stub keeps it off the network.
	s.stub("curl", `touch "$MARKERS/rhubarb-fetch"; exit 6`)
	fetch, err := os.ReadFile("../scripts/fetch-rhubarb.sh")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(dir, "scripts"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "scripts/fetch-rhubarb.sh"), fetch, 0o755); err != nil {
		t.Fatal(err)
	}
	s.stub("tts-server", `
touch "$MARKERS/tts-started"
trap 'kill "$child" 2>/dev/null; touch "$MARKERS/tts-stopped"; exit 0' TERM
sleep 30 &
child=$!
wait
`)
	s.stub("go", `
touch "$MARKERS/go-build"
cp "$MARKERS/../tts-server" bin/tts-server
`)
	s.stub("whisper-server", `
touch "$MARKERS/whisper-started"
trap 'kill "$child" 2>/dev/null; touch "$MARKERS/whisper-stopped"; exit 0' TERM
sleep 30 &
child=$!
wait
`)
	return s
}

func (s *stack) stub(name, body string) {
	s.t.Helper()
	path := filepath.Join(s.dir, name)
	script := "#!/usr/bin/env bash\nMARKERS=" + s.markers + "\n" + body
	if err := os.WriteFile(path, []byte(script), 0o755); err != nil {
		s.t.Fatal(err)
	}
}

func (s *stack) ran(marker string) bool {
	_, err := os.Stat(filepath.Join(s.markers, marker))
	return err == nil
}

func (s *stack) command() *exec.Cmd {
	cmd := exec.Command("bash", "run.sh")
	cmd.Dir = filepath.Join(s.dir, "server")
	// Run in its own process group so the test can interrupt the whole stack
	// the way Ctrl-C does; bash defers trap handling until the foreground
	// command returns, so signalling bash alone would wait for it.
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Env = append(os.Environ(),
		"PATH="+s.dir+string(os.PathListSeparator)+os.Getenv("PATH"),
		"WHISPER_BIN="+filepath.Join(s.dir, "whisper-server"),
		"WHISPER_MODEL="+filepath.Join(s.dir, "model.bin"),
	)
	return cmd
}

// waitFor polls for a marker; the stubs are separate processes, so their side
// effects are not immediate.
func (s *stack) waitFor(marker string, timeout time.Duration) bool {
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if s.ran(marker) {
			return true
		}
		time.Sleep(10 * time.Millisecond)
	}
	return false
}

// TestBuildFailureStartsNothing is the regression guard for a launcher that
// started Whisper first and only installed its cleanup trap afterwards: a
// compile error then exited under `set -e` and orphaned the Whisper process.
func TestBuildFailureStartsNothing(t *testing.T) {
	s := newStack(t)
	s.stub("go", `echo "cmd/tts-server/main.go:1:1: syntax error" >&2; exit 1`)

	output, err := s.command().CombinedOutput()
	if err == nil {
		t.Fatalf("run.sh should fail when the build fails; output: %s", output)
	}
	if !strings.Contains(string(output), "syntax error") {
		t.Errorf("the compiler's message should reach the user, got: %s", output)
	}
	if s.ran("whisper-started") {
		t.Error("Whisper must not be launched before the build succeeds")
	}
	if s.ran("bun-run") {
		t.Error("the orchestrator must not start when the build fails")
	}
}

// TestCleanupStopsChildren checks the other half: once children are running,
// leaving the script for any reason takes them down.
func TestCleanupStopsChildren(t *testing.T) {
	s := newStack(t)
	cmd := s.command()
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() {
		_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
		_, _ = cmd.Process.Wait()
	}()

	if !s.waitFor("go-build", 10*time.Second) {
		t.Fatal("the build never ran")
	}
	if !s.waitFor("whisper-started", 10*time.Second) {
		t.Fatal("Whisper never started")
	}
	if !s.waitFor("bun-run", 10*time.Second) {
		t.Fatal("the orchestrator never started")
	}

	if err := syscall.Kill(-cmd.Process.Pid, syscall.SIGINT); err != nil {
		t.Fatal(err)
	}
	_, _ = cmd.Process.Wait()
	if !s.waitFor("whisper-stopped", 10*time.Second) {
		t.Error("Whisper was left running after run.sh exited")
	}
	if !s.waitFor("tts-stopped", 10*time.Second) {
		t.Error("TTS was left running after run.sh exited")
	}
}

func TestTTSFailureStopsStartup(t *testing.T) {
	s := newStack(t)
	s.stub("tts-server", `exit 1`)
	output, err := s.command().CombinedOutput()
	if err == nil {
		t.Fatalf("launcher accepted a failed TTS server: %s", output)
	}
	if !strings.Contains(string(output), "tts-server died at startup") {
		t.Errorf("missing startup error: %s", output)
	}
	if s.ran("bun-run") {
		t.Error("orchestrator started without TTS")
	}
}

// TestMissingRhubarbIsFetchedInBackground covers the one prerequisite that is
// not in git: boot starts the download without waiting for it, and the stack
// comes up even when that download fails (offline box, jaw-flap fallback).
func TestMissingRhubarbIsFetchedInBackground(t *testing.T) {
	s := newStack(t)
	cmd := s.command()
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() {
		_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
		_, _ = cmd.Process.Wait()
	}()

	if !s.waitFor("bun-run", 10*time.Second) {
		t.Fatal("a failed Rhubarb fetch stopped the stack")
	}
	if !s.waitFor("rhubarb-fetch", 10*time.Second) {
		t.Error("Rhubarb was never fetched")
	}
}

// TestInstalledRhubarbIsNotRefetched: re-downloading 90 MB on every boot is the
// regression guarded here, at both levels — the launcher and the fetch script.
func TestInstalledRhubarbIsNotRefetched(t *testing.T) {
	s := newStack(t)
	rhubarb := filepath.Join(s.dir, "server/rhubarb")
	if err := os.MkdirAll(filepath.Join(rhubarb, "res"), 0o755); err != nil {
		t.Fatal(err)
	}
	binary := filepath.Join(rhubarb, "rhubarb")
	if err := os.WriteFile(binary, []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}

	cmd := s.command()
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() {
		_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
		_, _ = cmd.Process.Wait()
	}()

	if !s.waitFor("bun-run", 10*time.Second) {
		t.Fatal("the stack never started")
	}
	if s.ran("rhubarb-fetch") {
		t.Error("an installed Rhubarb was fetched again")
	}

	verify := exec.Command("bash", "scripts/fetch-rhubarb.sh")
	verify.Dir = s.dir
	verify.Env = append(os.Environ(), "PATH="+s.dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	if out, err := verify.CombinedOutput(); err != nil {
		t.Errorf("fetch script rejected an installed copy: %v: %s", err, out)
	} else if s.ran("rhubarb-fetch") {
		t.Error("the fetch script downloaded over an installed copy")
	}
}

// TestDotEnvReachesTheServices: bun reads .env itself, but the Go TTS server and
// whisper are launched from bash, so run.sh has to source the file for them.
func TestDotEnvReachesTheServices(t *testing.T) {
	s := newStack(t)
	if err := os.WriteFile(filepath.Join(s.dir, ".env"), []byte("TTS_TEST_MARKER=from-dotenv\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	s.stub("tts-server", `
[[ "${TTS_TEST_MARKER:-}" == from-dotenv ]] && touch "$MARKERS/dotenv-reached"
sleep 30
`)
	cmd := s.command()
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() {
		_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
		_, _ = cmd.Process.Wait()
	}()

	if !s.waitFor("dotenv-reached", 10*time.Second) {
		t.Error("run.sh did not pass .env to the TTS server")
	}
}
