package execution_test

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"go.laravel.com/process"

	"app/execution"
)

var spikeBinary string
var spikeDir string

func TestMain(m *testing.M) {
	dir, err := os.MkdirTemp("", "dokime-processspike-test-")
	if err != nil {
		panic(err)
	}
	spikeDir = dir
	spikeBinary = filepath.Join(dir, "processspike")
	build := exec.Command("go", "build", "-o", spikeBinary, filepath.Join("..", "cmd", "processspike"))
	if output, err := build.CombinedOutput(); err != nil {
		_ = os.RemoveAll(dir)
		panic(string(output) + err.Error())
	}
	code := m.Run()
	_ = os.RemoveAll(dir)
	os.Exit(code)
}

func TestDirectSuccessCapturesOutputAndPreservesArgv(t *testing.T) {
	res, err := laravelSpikeRunner(nil).Run(context.Background(), spikeBinary,
		"echo", "7", "stdout con espacios", "stderr con espacios", "argumento con espacios", "--flag=valor con espacios")
	if err != nil {
		t.Fatal(err)
	}
	if res.ExitCode != 7 {
		t.Fatalf("exit code = %d, want 7", res.ExitCode)
	}
	if res.ErrorOutput != "stderr con espacios\n" {
		t.Errorf("stderr = %q", res.ErrorOutput)
	}
	var payload struct {
		Args []string `json:"args"`
	}
	line, _, _ := strings.Cut(res.Output, "\n")
	if err := json.Unmarshal([]byte(line), &payload); err != nil {
		t.Fatalf("stdout no es JSON controlado: %v; stdout=%q", err, res.Output)
	}
	want := []string{"argumento con espacios", "--flag=valor con espacios"}
	if len(payload.Args) != len(want) {
		t.Fatalf("args = %#v, want %#v", payload.Args, want)
	}
	for i := range want {
		if payload.Args[i] != want[i] {
			t.Errorf("args[%d] = %q, want %q", i, payload.Args[i], want[i])
		}
	}
}

func TestMissingCommandIsAStartFailure(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "binario-controlado-inexistente")
	res, err := laravelSpikeRunner(nil).Run(context.Background(), missing)
	if res != nil {
		t.Fatalf("result = %+v, want nil for a process that never started", res)
	}
	var startErr *process.StartError
	if !errors.As(err, &startErr) {
		t.Fatalf("error = %T %v, want *process.StartError", err, err)
	}
	if !errors.Is(err, os.ErrNotExist) {
		t.Errorf("error does not wrap os.ErrNotExist: %v", err)
	}
}

func TestCancellationStopsSleepingDirectProcess(t *testing.T) {
	dir := t.TempDir()
	heartbeat := filepath.Join(dir, "direct.hb")
	running, err := laravelSpikeRunner(nil).Start(context.Background(), spikeBinary, "sleep", heartbeat, "0", "direct")
	if err != nil {
		t.Fatal(err)
	}
	if !waitForHeartbeat(heartbeat, 3, 3*time.Second) {
		t.Fatal("el proceso directo no empezó a escribir heartbeats")
	}
	res, err := running.Stop(100 * time.Millisecond)
	if err != nil {
		t.Fatalf("Stop: %v", err)
	}
	if res.ExitCode != -1 {
		t.Errorf("exit code = %d, want -1", res.ExitCode)
	}
	if !heartbeatStops(heartbeat, 300*time.Millisecond) {
		t.Error("el heartbeat del proceso directo siguió avanzando después de cancelar")
	}
}

func TestExplicitTimeoutStopsDirectProcess(t *testing.T) {
	dir := t.TempDir()
	heartbeat := filepath.Join(dir, "timeout.hb")
	timeout := 250 * time.Millisecond
	started := time.Now()
	_, err := laravelSpikeRunner(&timeout).Run(context.Background(), spikeBinary, "sleep", heartbeat, "0", "direct")
	elapsed := time.Since(started)
	var timeoutErr *process.TimeoutError
	if !errors.As(err, &timeoutErr) {
		t.Fatalf("error = %T %v, want *process.TimeoutError", err, err)
	}
	if timeoutErr.Timeout != timeout {
		t.Errorf("timeout error duration = %s, want %s", timeoutErr.Timeout, timeout)
	}
	if elapsed < 200*time.Millisecond || elapsed > 2*time.Second {
		t.Errorf("elapsed = %s, outside expected margin around %s", elapsed, timeout)
	}
	if !heartbeatStops(heartbeat, 300*time.Millisecond) {
		t.Error("el heartbeat del proceso directo siguió avanzando después del timeout")
	}
}

func TestCancellationStopsUnixProcessTree(t *testing.T) {
	dir := t.TempDir()
	running, err := laravelSpikeRunner(nil).Start(context.Background(), spikeBinary, "tree", "--dir", dir)
	if err != nil {
		t.Fatal(err)
	}
	if !waitForTree(dir, 4*time.Second) {
		t.Fatal("el árbol controlado no llegó a parent+child+grandchild activos")
	}
	if _, err := running.Stop(100 * time.Millisecond); err != nil {
		t.Fatalf("Stop: %v", err)
	}
	for _, role := range []string{"parent", "child", "grandchild"} {
		if !heartbeatStops(filepath.Join(dir, role+".hb"), 350*time.Millisecond) {
			t.Errorf("heartbeat %s siguió avanzando después de cancelar el grupo", role)
		}
	}
}

func TestTimeoutStopsUnixProcessTree(t *testing.T) {
	dir := t.TempDir()
	timeout := 600 * time.Millisecond
	_, err := laravelSpikeRunner(&timeout).Run(context.Background(), spikeBinary, "tree", "--dir", dir)
	var timeoutErr *process.TimeoutError
	if !errors.As(err, &timeoutErr) {
		t.Fatalf("error = %T %v, want *process.TimeoutError", err, err)
	}
	for _, role := range []string{"parent", "child", "grandchild"} {
		path := filepath.Join(dir, role+".hb")
		if heartbeatCount(path) == 0 {
			t.Errorf("heartbeat %s no llegó a existir antes del timeout", role)
		}
		if !heartbeatStops(path, 350*time.Millisecond) {
			t.Errorf("heartbeat %s siguió avanzando después del timeout", role)
		}
	}
}

func TestCancellationAfterExitDoesNotOverwriteNormalResult(t *testing.T) {
	running, err := laravelSpikeRunner(nil).Start(context.Background(), spikeBinary, "echo", "0", "terminado", "", "argumento con espacios")
	if err != nil {
		t.Fatal(err)
	}
	first, err := running.Wait()
	if err != nil {
		t.Fatal(err)
	}
	second, err := running.Stop(50 * time.Millisecond)
	if err != nil {
		t.Fatalf("Stop después de exit: %v", err)
	}
	if first.ExitCode != 0 || second.ExitCode != 0 {
		t.Errorf("exit codes first/second = %d/%d, want 0/0", first.ExitCode, second.ExitCode)
	}
}

func TestStdoutAndStderrCanStreamToFilesWithoutBufferingResult(t *testing.T) {
	dir := t.TempDir()
	stdoutPath := filepath.Join(dir, "stdout.log")
	stderrPath := filepath.Join(dir, "stderr.log")
	stdout, err := os.Create(stdoutPath)
	if err != nil {
		t.Fatal(err)
	}
	stderr, err := os.Create(stderrPath)
	if err != nil {
		t.Fatal(err)
	}
	runner := laravelSpikeRunner(nil).Stdout(stdout).Stderr(stderr).Quietly()
	res, err := runner.Run(context.Background(), spikeBinary, "echo", "0", "stream stdout", "stream stderr")
	if closeErr := stdout.Close(); closeErr != nil {
		t.Fatal(closeErr)
	}
	if closeErr := stderr.Close(); closeErr != nil {
		t.Fatal(closeErr)
	}
	if err != nil {
		t.Fatal(err)
	}
	if res.Output != "" || res.ErrorOutput != "" {
		t.Errorf("Quietly result output/error = %q/%q, want empty", res.Output, res.ErrorOutput)
	}
	stdoutBytes, _ := os.ReadFile(stdoutPath)
	stderrBytes, _ := os.ReadFile(stderrPath)
	if !strings.Contains(string(stdoutBytes), "stream stdout") {
		t.Errorf("stdout.log = %q", stdoutBytes)
	}
	if string(stderrBytes) != "stream stderr\n" {
		t.Errorf("stderr.log = %q", stderrBytes)
	}
}

func TestDomainTimeoutTranslationIsExplicit(t *testing.T) {
	tests := []struct {
		name    string
		timeout *time.Duration
		want    time.Duration
	}{
		{name: "null means disabled", timeout: nil, want: 0},
		{name: "duration is exact", timeout: durationPtr(37 * time.Millisecond), want: 37 * time.Millisecond},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			fake := &captureProcessFake{}
			runner := process.New(process.Options{})
			runner.Fake(fake)
			runner = execution.WithDomainTimeout(runner, test.timeout)
			if _, err := runner.Run(context.Background(), "comando-controlado"); err != nil {
				t.Fatal(err)
			}
			if fake.command == nil {
				t.Fatal("el fake no capturó el comando")
			}
			if fake.command.Timeout != test.want {
				t.Errorf("Command.Timeout = %s, want %s", fake.command.Timeout, test.want)
			}
		})
	}
}

type captureProcessFake struct {
	command *process.Command
}

func (f *captureProcessFake) Run(cmd *process.Command) (*process.Result, error) {
	f.command = cmd

	return &process.Result{Command: cmd.String(), ExitCode: 0}, nil
}

func laravelSpikeRunner(timeout *time.Duration) *process.Runner {
	return execution.WithDomainTimeout(process.New(process.Options{BasePath: spikeDir}), timeout)
}

func durationPtr(duration time.Duration) *time.Duration {
	return &duration
}

func waitForHeartbeat(path string, count int, timeout time.Duration) bool {
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if heartbeatCount(path) >= count {
			return true
		}
		time.Sleep(15 * time.Millisecond)
	}

	return false
}

func waitForTree(dir string, timeout time.Duration) bool {
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if heartbeatCount(filepath.Join(dir, "parent.hb")) >= 2 &&
			heartbeatCount(filepath.Join(dir, "child.hb")) >= 2 &&
			heartbeatCount(filepath.Join(dir, "grandchild.hb")) >= 2 {
			return true
		}
		time.Sleep(20 * time.Millisecond)
	}

	return false
}

func heartbeatCount(path string) int {
	data, err := os.ReadFile(path)
	if err != nil {
		return 0
	}

	return strings.Count(string(data), "\n")
}

func heartbeatStops(path string, window time.Duration) bool {
	before := heartbeatCount(path)
	time.Sleep(window)

	return heartbeatCount(path) == before
}
