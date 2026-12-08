package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"

	"go.laravel.com/process"

	"app/execution"
)

type scenarioReport struct {
	Scenario string         `json:"scenario"`
	Platform string         `json:"platform"`
	OK       bool           `json:"ok"`
	Skipped  bool           `json:"skipped,omitempty"`
	Error    string         `json:"error,omitempty"`
	Details  map[string]any `json:"details,omitempty"`
}

func runScenario(args []string) error {
	if len(args) < 1 {
		return fmt.Errorf("scenario requiere nombre")
	}
	name := args[0]
	flags := flag.NewFlagSet("scenario", flag.ContinueOnError)
	bin := flags.String("bin", "", "binario processspike controlado")
	dir := flags.String("dir", "", "directorio base controlado")
	if err := flags.Parse(args[1:]); err != nil {
		return err
	}
	if *bin == "" || *dir == "" {
		return fmt.Errorf("scenario requiere --bin y --dir")
	}
	runDir := filepath.Join(*dir, name+"-"+time.Now().Format("20060102-150405.000000000"))
	if err := os.MkdirAll(runDir, 0o777); err != nil {
		return err
	}

	var report scenarioReport
	switch name {
	case "direct-success":
		report = scenarioDirectSuccess(*bin, runDir)
	case "start-failure":
		report = scenarioStartFailure(runDir)
	case "cancel-direct":
		report = scenarioCancelDirect(*bin, runDir)
	case "cancel-tree-laravel":
		report = scenarioCancelTreeLaravel(*bin, runDir)
	case "timeout-tree-laravel":
		report = scenarioTimeoutTreeLaravel(*bin, runDir)
	case "cancel-tree-taskkill":
		report = scenarioCancelTreeTaskkill(*bin, runDir)
	case "cancel-tree-child-exited-laravel":
		report = scenarioChildExitedLaravel(*bin, runDir)
	case "cancel-tree-child-exited-taskkill":
		report = scenarioChildExitedTaskkill(*bin, runDir)
	case "cancel-tree-child-exited-job":
		report = runJobChildExitedScenario(*bin, runDir)
	case "cancel-tree-job-immediate", "cancel-tree-job-suspended", "cancel-tree-job-late", "timeout-tree-job", "job-breakaway":
		report = runJobScenario(name, *bin, runDir)
	case "cancel-after-exit":
		report = scenarioCancelAfterExit(*bin, runDir)
	case "paths-with-spaces":
		report = scenarioPathsWithSpaces(*bin, runDir)
	default:
		return fmt.Errorf("scenario desconocido %q", name)
	}
	report.Platform = runtime.GOOS + "/" + runtime.GOARCH
	if report.Details == nil {
		report.Details = map[string]any{}
	}
	report.Details["dir"] = runDir

	data, err := json.MarshalIndent(report, "", "  ")
	if err != nil {
		return err
	}
	fmt.Println(string(data))

	return nil
}

func laravelRunner(dir string, timeout *time.Duration) *process.Runner {
	runner := process.New(process.Options{BasePath: dir})

	return execution.WithDomainTimeout(runner, timeout)
}

func scenarioDirectSuccess(bin, dir string) scenarioReport {
	res, err := laravelRunner(dir, nil).Run(context.Background(), bin,
		"echo", "7", "stdout con espacios", "stderr con espacios", "argumento con espacios", "--flag=valor con espacios")
	if err != nil {
		return failureReport("direct-success", err)
	}
	var payload struct {
		Args []string `json:"args"`
	}
	decodeErr := json.Unmarshal([]byte(firstLine(res.Output)), &payload)
	ok := res.ExitCode == 7 &&
		res.ErrorOutput == "stderr con espacios\n" &&
		decodeErr == nil &&
		len(payload.Args) == 2 &&
		payload.Args[0] == "argumento con espacios" &&
		payload.Args[1] == "--flag=valor con espacios"

	return scenarioReport{
		Scenario: "direct-success",
		OK:       ok,
		Details: map[string]any{
			"exit_code": res.ExitCode,
			"stdout":    res.Output,
			"stderr":    res.ErrorOutput,
			"argv":      payload.Args,
			"decode_error": errorString(
				decodeErr,
			),
		},
	}
}

func scenarioStartFailure(dir string) scenarioReport {
	missing := filepath.Join(dir, "binario-controlado-inexistente")
	_, err := laravelRunner(dir, nil).Run(context.Background(), missing)
	var startErr *process.StartError
	ok := errors.As(err, &startErr)

	return scenarioReport{
		Scenario: "start-failure",
		OK:       ok,
		Details: map[string]any{
			"error":        errorString(err),
			"error_kind":   processErrorKind(err),
			"is_not_found": errors.Is(err, exec.ErrNotFound),
		},
	}
}

func scenarioCancelDirect(bin, dir string) scenarioReport {
	heartbeat := filepath.Join(dir, "direct.hb")
	running, err := laravelRunner(dir, nil).Start(context.Background(), bin, "sleep", heartbeat, "0", "direct")
	if err != nil {
		return failureReport("cancel-direct", err)
	}
	active := waitHeartbeat(heartbeat, 3, 3*time.Second)
	res, stopErr := running.Stop(100 * time.Millisecond)
	stopped, before, after := heartbeatStopped(heartbeat, 300*time.Millisecond)
	exitCode := -999
	if res != nil {
		exitCode = res.ExitCode
	}
	ok := active && stopErr == nil && exitCode == -1 && stopped

	return scenarioReport{
		Scenario: "cancel-direct",
		OK:       ok,
		Details: map[string]any{
			"pid": running.PID(), "active_before_cancel": active, "exit_code": exitCode,
			"stop_error": errorString(stopErr), "heartbeat_stopped": stopped,
			"heartbeats_before_window": before, "heartbeats_after_window": after,
		},
	}
}

func scenarioCancelTreeLaravel(bin, dir string) scenarioReport {
	running, err := laravelRunner(dir, nil).Start(context.Background(), bin, "tree", "--dir", dir)
	if err != nil {
		return failureReport("cancel-tree-laravel", err)
	}
	active := waitTreeActive(dir, 4*time.Second)
	res, stopErr := running.Stop(100 * time.Millisecond)
	observation := observeTree(dir, 350*time.Millisecond)
	cleanup := cleanupSurvivingTree(dir)
	exitCode := -999
	if res != nil {
		exitCode = res.ExitCode
	}
	expected := observation["parent_stopped"] == true
	if runtime.GOOS == "windows" {
		expected = expected && observation["child_stopped"] == false
	} else {
		expected = expected && observation["child_stopped"] == true && observation["grandchild_stopped"] == true
	}

	return scenarioReport{
		Scenario: "cancel-tree-laravel",
		OK:       active && stopErr == nil && expected,
		Details: map[string]any{
			"pid": running.PID(), "active_before_cancel": active, "exit_code": exitCode,
			"stop_error": errorString(stopErr), "observation": observation, "cleanup": cleanup,
		},
	}
}

func scenarioTimeoutTreeLaravel(bin, dir string) scenarioReport {
	timeout := 250 * time.Millisecond
	running, err := laravelRunner(dir, &timeout).Start(context.Background(), bin, "tree", "--dir", dir)
	if err != nil {
		return failureReport("timeout-tree-laravel", err)
	}
	active := waitTreeActive(dir, 4*time.Second)
	started := time.Now()
	_, waitErr := running.Wait()
	elapsed := time.Since(started)
	observation := observeTree(dir, 350*time.Millisecond)
	cleanup := cleanupSurvivingTree(dir)
	var timeoutErr *process.TimeoutError
	expected := errors.As(waitErr, &timeoutErr) && observation["parent_stopped"] == true
	if runtime.GOOS == "windows" {
		expected = expected && observation["child_stopped"] == false
	} else {
		expected = expected && observation["child_stopped"] == true && observation["grandchild_stopped"] == true
	}

	return scenarioReport{
		Scenario: "timeout-tree-laravel",
		OK:       active && expected,
		Details: map[string]any{
			"pid": running.PID(), "active_before_timeout": active, "wait_error": errorString(waitErr),
			"error_kind": processErrorKind(waitErr), "wait_elapsed_ms": elapsed.Milliseconds(),
			"configured_timeout_ms": timeout.Milliseconds(), "observation": observation, "cleanup": cleanup,
		},
	}
}

func scenarioCancelTreeTaskkill(bin, dir string) scenarioReport {
	if runtime.GOOS != "windows" {
		return scenarioReport{Scenario: "cancel-tree-taskkill", Skipped: true, OK: true, Details: map[string]any{"reason": "taskkill solo existe en Windows"}}
	}
	running, err := laravelRunner(dir, nil).Start(context.Background(), bin, "tree", "--dir", dir)
	if err != nil {
		return failureReport("cancel-tree-taskkill", err)
	}
	active := waitTreeActive(dir, 4*time.Second)
	pid := running.PID()
	output, taskkillErr := exec.Command("taskkill", "/T", "/F", "/PID", strconv.Itoa(pid)).CombinedOutput()
	_, waitErr := running.Wait()
	observation := observeTree(dir, 350*time.Millisecond)
	cleanup := cleanupSurvivingTree(dir)
	ok := active && taskkillErr == nil && observation["parent_stopped"] == true && observation["child_stopped"] == true && observation["grandchild_stopped"] == true

	return scenarioReport{
		Scenario: "cancel-tree-taskkill",
		OK:       ok,
		Details: map[string]any{
			"pid": pid, "active_before_cancel": active, "taskkill_error": errorString(taskkillErr),
			"taskkill_output": string(output), "wait_error": errorString(waitErr),
			"observation": observation, "cleanup": cleanup,
		},
	}
}

func scenarioChildExitedLaravel(bin, dir string) scenarioReport {
	running, err := laravelRunner(dir, nil).Start(context.Background(), bin, "tree", "--dir", dir, "--child-duration-ms", "300")
	if err != nil {
		return failureReport("cancel-tree-child-exited-laravel", err)
	}
	active := waitTreeActive(dir, 4*time.Second)
	time.Sleep(650 * time.Millisecond)
	beforeCancel := observeTree(dir, 100*time.Millisecond)
	_, stopErr := running.Stop(100 * time.Millisecond)
	observation := observeTree(dir, 350*time.Millisecond)
	cleanup := cleanupSurvivingTree(dir)
	measured := active && beforeCancel["child_stopped"] == true && beforeCancel["grandchild_stopped"] == false && stopErr == nil

	return scenarioReport{
		Scenario: "cancel-tree-child-exited-laravel",
		OK:       measured,
		Details: map[string]any{
			"pid": running.PID(), "active_before_child_exit": active, "before_cancel": beforeCancel,
			"stop_error": errorString(stopErr), "observation": observation,
			"all_tree_stopped": observation["parent_stopped"] == true && observation["child_stopped"] == true && observation["grandchild_stopped"] == true,
			"cleanup":          cleanup,
		},
	}
}

func scenarioChildExitedTaskkill(bin, dir string) scenarioReport {
	if runtime.GOOS != "windows" {
		return scenarioReport{Scenario: "cancel-tree-child-exited-taskkill", Skipped: true, OK: true, Details: map[string]any{"reason": "taskkill solo existe en Windows"}}
	}
	running, err := laravelRunner(dir, nil).Start(context.Background(), bin, "tree", "--dir", dir, "--child-duration-ms", "300")
	if err != nil {
		return failureReport("cancel-tree-child-exited-taskkill", err)
	}
	active := waitTreeActive(dir, 4*time.Second)
	time.Sleep(650 * time.Millisecond)
	beforeCancel := observeTree(dir, 100*time.Millisecond)
	pid := running.PID()
	output, taskkillErr := exec.Command("taskkill", "/T", "/F", "/PID", strconv.Itoa(pid)).CombinedOutput()
	_, waitErr := running.Wait()
	observation := observeTree(dir, 350*time.Millisecond)
	cleanup := cleanupSurvivingTree(dir)
	measured := active && beforeCancel["child_stopped"] == true && beforeCancel["grandchild_stopped"] == false

	return scenarioReport{
		Scenario: "cancel-tree-child-exited-taskkill",
		OK:       measured,
		Details: map[string]any{
			"pid": pid, "active_before_child_exit": active, "before_cancel": beforeCancel,
			"taskkill_error": errorString(taskkillErr), "taskkill_output": string(output), "wait_error": errorString(waitErr),
			"observation":      observation,
			"all_tree_stopped": observation["parent_stopped"] == true && observation["child_stopped"] == true && observation["grandchild_stopped"] == true,
			"cleanup":          cleanup,
		},
	}
}

func scenarioCancelAfterExit(bin, dir string) scenarioReport {
	running, err := laravelRunner(dir, nil).Start(context.Background(), bin, "echo", "0", "terminado", "", "argumento con espacios")
	if err != nil {
		return failureReport("cancel-after-exit", err)
	}
	first, waitErr := running.Wait()
	second, stopErr := running.Stop(50 * time.Millisecond)
	firstExit, secondExit := -999, -999
	if first != nil {
		firstExit = first.ExitCode
	}
	if second != nil {
		secondExit = second.ExitCode
	}
	ok := waitErr == nil && stopErr == nil && firstExit == 0 && secondExit == 0

	return scenarioReport{
		Scenario: "cancel-after-exit",
		OK:       ok,
		Details: map[string]any{
			"wait_error": errorString(waitErr), "stop_error": errorString(stopErr),
			"first_exit_code": firstExit, "stop_after_exit_code": secondExit,
		},
	}
}

func scenarioPathsWithSpaces(bin, dir string) scenarioReport {
	targetDir := filepath.Join(dir, "directorio con espacios")
	if err := os.MkdirAll(targetDir, 0o777); err != nil {
		return failureReport("paths-with-spaces", err)
	}
	name := "processspike copiado"
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	target := filepath.Join(targetDir, name)
	data, err := os.ReadFile(bin)
	if err == nil {
		err = os.WriteFile(target, data, 0o777)
	}
	if err != nil {
		return failureReport("paths-with-spaces", err)
	}
	res, err := laravelRunner(dir, nil).Run(context.Background(), target, "echo", "3", "path con espacios", "stderr", "valor con espacios")
	if err != nil {
		return failureReport("paths-with-spaces", err)
	}

	return scenarioReport{
		Scenario: "paths-with-spaces",
		OK:       res.ExitCode == 3 && strings.Contains(res.Output, "valor con espacios"),
		Details:  map[string]any{"target": target, "exit_code": res.ExitCode, "stdout": res.Output, "stderr": res.ErrorOutput},
	}
}

func waitTreeActive(dir string, timeout time.Duration) bool {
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

func observeTree(dir string, window time.Duration) map[string]any {
	observation := map[string]any{}
	for _, role := range []string{"parent", "child", "grandchild"} {
		stopped, before, after := heartbeatStopped(filepath.Join(dir, role+".hb"), window)
		observation[role+"_stopped"] = stopped
		observation[role+"_before"] = before
		observation[role+"_after"] = after
		observation[role+"_pid"] = heartbeatPID(filepath.Join(dir, role+".hb"))
	}

	return observation
}

func heartbeatPID(path string) int {
	data, err := os.ReadFile(path)
	if err != nil {
		return 0
	}
	lines := strings.Split(strings.TrimSpace(string(data)), "\n")
	if len(lines) == 0 {
		return 0
	}
	fields := strings.Fields(lines[len(lines)-1])
	if len(fields) < 2 {
		return 0
	}
	pid, _ := strconv.Atoi(fields[1])

	return pid
}

func cleanupSurvivingTree(dir string) map[string]any {
	cleanup := map[string]any{}
	if runtime.GOOS != "windows" {
		cleanup["needed"] = false
		return cleanup
	}
	actions := []map[string]any{}
	for _, role := range []string{"child", "grandchild"} {
		path := filepath.Join(dir, role+".hb")
		stopped, _, _ := heartbeatStopped(path, 100*time.Millisecond)
		if stopped {
			continue
		}
		pid := heartbeatPID(path)
		if pid <= 0 {
			actions = append(actions, map[string]any{"role": role, "error": "no se pudo identificar pid del proceso controlado activo"})
			continue
		}
		output, err := exec.Command("taskkill", "/T", "/F", "/PID", strconv.Itoa(pid)).CombinedOutput()
		actions = append(actions, map[string]any{"role": role, "pid": pid, "error": errorString(err), "output": string(output)})
	}
	cleanup["needed"] = len(actions) > 0
	cleanup["actions"] = actions

	return cleanup
}

func processErrorKind(err error) string {
	if err == nil {
		return ""
	}
	var startErr *process.StartError
	var timeoutErr *process.TimeoutError
	switch {
	case errors.As(err, &startErr):
		return "start_failed"
	case errors.As(err, &timeoutErr):
		return "timed_out"
	case errors.Is(err, context.Canceled):
		return "context_canceled"
	default:
		return "other"
	}
}

func failureReport(name string, err error) scenarioReport {
	return scenarioReport{Scenario: name, OK: false, Error: errorString(err), Details: map[string]any{"error_kind": processErrorKind(err)}}
}

func errorString(err error) string {
	if err == nil {
		return ""
	}

	return err.Error()
}

func firstLine(text string) string {
	line, _, _ := strings.Cut(text, "\n")

	return line
}
