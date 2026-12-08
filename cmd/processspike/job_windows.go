package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

func runJobScenario(name, bin, dir string) scenarioReport {
	switch name {
	case "cancel-tree-job-immediate":
		return scenarioJobTree(name, bin, dir, false, false)
	case "cancel-tree-job-suspended":
		return scenarioJobTree(name, bin, dir, true, false)
	case "cancel-tree-job-late":
		return scenarioJobLate(name, bin, dir)
	case "timeout-tree-job":
		return scenarioJobTimeout(name, bin, dir)
	case "job-breakaway":
		return scenarioJobTree(name, bin, dir, true, true)
	default:
		return failureReport(name, fmt.Errorf("escenario job desconocido"))
	}
}

func scenarioJobTree(name, bin, dir string, suspended, breakaway bool) scenarioReport {
	args := []string{"tree", "--dir", dir}
	if breakaway {
		args = append(args, "--breakaway")
	}
	cmd, job, err := startJobProcess(bin, args, dir, suspended)
	if err != nil {
		return failureReport(name, err)
	}
	defer windows.CloseHandle(job)
	active := waitTreeActive(dir, 4*time.Second)
	terminateErr := windows.TerminateJobObject(job, 1)
	waitErr, waitTimedOut := waitCommand(cmd, 3*time.Second)
	observation := observeTree(dir, 350*time.Millisecond)
	cleanup := cleanupSurvivingTree(dir)
	spawnErrors := readSpawnErrors(dir)
	allStopped := observation["parent_stopped"] == true && observation["child_stopped"] == true && observation["grandchild_stopped"] == true
	ok := active && terminateErr == nil && !waitTimedOut && allStopped
	if name == "job-breakaway" {
		ok = terminateErr == nil && !waitTimedOut
	}

	return scenarioReport{
		Scenario: name,
		OK:       ok,
		Details: map[string]any{
			"pid": cmd.Process.Pid, "suspended_start": suspended, "breakaway_requested": breakaway,
			"active_before_terminate": active, "terminate_error": errorString(terminateErr),
			"wait_error": errorString(waitErr), "wait_timed_out": waitTimedOut,
			"observation": observation, "spawn_errors": spawnErrors, "cleanup": cleanup,
		},
	}
}

func scenarioJobLate(name, bin, dir string) scenarioReport {
	cmd := exec.Command(bin, "tree", "--dir", dir)
	if err := cmd.Start(); err != nil {
		return failureReport(name, err)
	}
	active := waitTreeActive(dir, 4*time.Second)
	job, jobErr := createJob()
	assignErr := error(nil)
	terminateErr := error(nil)
	if jobErr == nil {
		assignErr = assignProcess(job, cmd.Process.Pid)
		if assignErr == nil {
			terminateErr = windows.TerminateJobObject(job, 1)
		}
	}
	waitErr, waitTimedOut := waitCommand(cmd, 3*time.Second)
	observation := observeTree(dir, 350*time.Millisecond)
	cleanup := cleanupSurvivingTree(dir)
	if job != 0 {
		_ = windows.CloseHandle(job)
	}
	parentStopped := observation["parent_stopped"] == true
	descendantsStopped := observation["child_stopped"] == true && observation["grandchild_stopped"] == true
	ok := active && jobErr == nil && assignErr == nil && terminateErr == nil && !waitTimedOut && parentStopped && !descendantsStopped

	return scenarioReport{
		Scenario: name,
		OK:       ok,
		Details: map[string]any{
			"pid": cmd.Process.Pid, "active_before_assign": active, "create_job_error": errorString(jobErr),
			"assign_error": errorString(assignErr), "terminate_error": errorString(terminateErr),
			"wait_error": errorString(waitErr), "wait_timed_out": waitTimedOut,
			"observation": observation, "expected_limitation": "los hijos creados antes de asignar el proceso al Job no entran retroactivamente",
			"cleanup": cleanup,
		},
	}
}

func runJobChildExitedScenario(bin, dir string) scenarioReport {
	cmd, job, err := startJobProcess(bin, []string{"tree", "--dir", dir, "--child-duration-ms", "300"}, dir, true)
	if err != nil {
		return failureReport("cancel-tree-child-exited-job", err)
	}
	defer windows.CloseHandle(job)
	active := waitTreeActive(dir, 4*time.Second)
	time.Sleep(650 * time.Millisecond)
	beforeCancel := observeTree(dir, 100*time.Millisecond)
	terminateErr := windows.TerminateJobObject(job, 1)
	waitErr, waitTimedOut := waitCommand(cmd, 3*time.Second)
	observation := observeTree(dir, 350*time.Millisecond)
	cleanup := cleanupSurvivingTree(dir)
	allStopped := observation["parent_stopped"] == true && observation["child_stopped"] == true && observation["grandchild_stopped"] == true
	measured := active && beforeCancel["child_stopped"] == true && beforeCancel["grandchild_stopped"] == false && terminateErr == nil && !waitTimedOut

	return scenarioReport{
		Scenario: "cancel-tree-child-exited-job",
		OK:       measured && allStopped,
		Details: map[string]any{
			"pid": cmd.Process.Pid, "active_before_child_exit": active, "before_cancel": beforeCancel,
			"terminate_error": errorString(terminateErr), "wait_error": errorString(waitErr), "wait_timed_out": waitTimedOut,
			"observation": observation, "all_tree_stopped": allStopped, "cleanup": cleanup,
		},
	}
}

func scenarioJobTimeout(name, bin, dir string) scenarioReport {
	cmd, job, err := startJobProcess(bin, []string{"tree", "--dir", dir}, dir, true)
	if err != nil {
		return failureReport(name, err)
	}
	defer windows.CloseHandle(job)
	active := waitTreeActive(dir, 4*time.Second)
	started := time.Now()
	timer := time.AfterFunc(250*time.Millisecond, func() {
		_ = windows.TerminateJobObject(job, 1)
	})
	waitErr, waitTimedOut := waitCommand(cmd, 3*time.Second)
	elapsed := time.Since(started)
	timer.Stop()
	observation := observeTree(dir, 350*time.Millisecond)
	cleanup := cleanupSurvivingTree(dir)
	allStopped := observation["parent_stopped"] == true && observation["child_stopped"] == true && observation["grandchild_stopped"] == true

	return scenarioReport{
		Scenario: name,
		OK:       active && !waitTimedOut && allStopped && elapsed >= 200*time.Millisecond && elapsed < 2*time.Second,
		Details: map[string]any{
			"pid": cmd.Process.Pid, "active_before_timeout": active, "configured_timeout_ms": 250,
			"elapsed_ms": elapsed.Milliseconds(), "wait_error": errorString(waitErr), "wait_timed_out": waitTimedOut,
			"observation": observation, "cleanup": cleanup,
		},
	}
}

func startJobProcess(program string, args []string, dir string, suspended bool) (*exec.Cmd, windows.Handle, error) {
	cmd := exec.Command(program, args...)
	cmd.Dir = dir
	if suspended {
		cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: windows.CREATE_SUSPENDED}
	}
	if err := cmd.Start(); err != nil {
		return nil, 0, err
	}
	job, err := createJob()
	if err == nil {
		err = assignProcess(job, cmd.Process.Pid)
	}
	if err != nil {
		_ = cmd.Process.Kill()
		_, _ = waitCommand(cmd, time.Second)
		if job != 0 {
			_ = windows.CloseHandle(job)
		}
		return nil, 0, err
	}
	if suspended {
		if err := resumeProcessThreads(cmd.Process.Pid); err != nil {
			_ = windows.TerminateJobObject(job, 1)
			_, _ = waitCommand(cmd, time.Second)
			_ = windows.CloseHandle(job)
			return nil, 0, err
		}
	}

	return cmd, job, nil
}

func createJob() (windows.Handle, error) {
	job, err := windows.CreateJobObject(nil, nil)
	if err != nil {
		return 0, fmt.Errorf("CreateJobObject: %w", err)
	}
	info := windows.JOBOBJECT_EXTENDED_LIMIT_INFORMATION{}
	info.BasicLimitInformation.LimitFlags = windows.JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE
	_, err = windows.SetInformationJobObject(job, windows.JobObjectExtendedLimitInformation, uintptr(unsafe.Pointer(&info)), uint32(unsafe.Sizeof(info)))
	if err != nil {
		_ = windows.CloseHandle(job)
		return 0, fmt.Errorf("SetInformationJobObject: %w", err)
	}

	return job, nil
}

func assignProcess(job windows.Handle, pid int) error {
	process, err := windows.OpenProcess(windows.PROCESS_SET_QUOTA|windows.PROCESS_TERMINATE|windows.PROCESS_QUERY_INFORMATION, false, uint32(pid))
	if err != nil {
		return fmt.Errorf("OpenProcess(%d): %w", pid, err)
	}
	defer windows.CloseHandle(process)
	if err := windows.AssignProcessToJobObject(job, process); err != nil {
		return fmt.Errorf("AssignProcessToJobObject(%d): %w", pid, err)
	}

	return nil
}

func resumeProcessThreads(pid int) error {
	snapshot, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPTHREAD, 0)
	if err != nil {
		return fmt.Errorf("CreateToolhelp32Snapshot: %w", err)
	}
	defer windows.CloseHandle(snapshot)
	entry := windows.ThreadEntry32{Size: uint32(unsafe.Sizeof(windows.ThreadEntry32{}))}
	resumed := 0
	for err := windows.Thread32First(snapshot, &entry); err == nil; err = windows.Thread32Next(snapshot, &entry) {
		if entry.OwnerProcessID != uint32(pid) {
			continue
		}
		thread, openErr := windows.OpenThread(windows.THREAD_SUSPEND_RESUME, false, entry.ThreadID)
		if openErr != nil {
			return fmt.Errorf("OpenThread(%d): %w", entry.ThreadID, openErr)
		}
		_, resumeErr := windows.ResumeThread(thread)
		closeErr := windows.CloseHandle(thread)
		if resumeErr != nil {
			return fmt.Errorf("ResumeThread(%d): %w", entry.ThreadID, resumeErr)
		}
		if closeErr != nil {
			return fmt.Errorf("CloseHandle(thread %d): %w", entry.ThreadID, closeErr)
		}
		resumed++
	}
	if resumed == 0 {
		return fmt.Errorf("no se encontraron threads reanudables del proceso %d", pid)
	}

	return nil
}

func waitCommand(cmd *exec.Cmd, timeout time.Duration) (error, bool) {
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	select {
	case err := <-done:
		return err, false
	case <-time.After(timeout):
		_ = cmd.Process.Kill()
		return <-done, true
	}
}

func readSpawnErrors(dir string) map[string]string {
	errors := map[string]string{}
	for _, role := range []string{"parent", "child"} {
		data, err := os.ReadFile(filepath.Join(dir, "spawn-error-"+role+".log"))
		if err == nil {
			errors[role] = string(data)
		}
	}

	return errors
}
