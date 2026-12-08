package main

import (
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"time"
)

func main() {
	os.Exit(run(os.Args))
}

func run(argv []string) int {
	if len(argv) < 2 {
		usage()
		return 2
	}

	var code int
	var err error
	switch argv[1] {
	case "echo":
		code, err = runEcho(argv[2:])
	case "sleep":
		err = runSleep(argv[2:])
	case "tree":
		err = runTree(argv[2:])
	case "treechild":
		err = runTreeChild(argv[2:])
	case "treegrandchild":
		err = runTreeGrandchild(argv[2:])
	case "scenario":
		err = runScenario(argv[2:])
	default:
		usage()
		return 2
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "processspike:", err)
		return 1
	}

	return code
}

func usage() {
	fmt.Fprintln(os.Stderr, `uso controlado:
  processspike echo <exit> <stdout> <stderr> [args...]
  processspike sleep <heartbeat-file> [duration-ms] [role]
  processspike tree --dir <dir> [--child-delay-ms n] [--breakaway]
  processspike scenario <nombre> --bin <processspike> --dir <dir>`)
}

func runEcho(args []string) (int, error) {
	if len(args) < 3 {
		return 2, fmt.Errorf("echo requiere exit, stdout y stderr")
	}
	code, err := strconv.Atoi(args[0])
	if err != nil {
		return 2, fmt.Errorf("exit inválido: %w", err)
	}

	payload, err := json.Marshal(map[string]any{
		"pid":  os.Getpid(),
		"out":  args[1],
		"args": args[3:],
	})
	if err != nil {
		return 2, err
	}
	fmt.Println(string(payload))
	fmt.Fprintln(os.Stderr, args[2])

	return code, nil
}

func runSleep(args []string) error {
	if len(args) < 1 {
		return fmt.Errorf("sleep requiere heartbeat-file")
	}
	duration := time.Duration(0)
	if len(args) > 1 && args[1] != "" {
		ms, err := strconv.Atoi(args[1])
		if err != nil {
			return fmt.Errorf("duration-ms inválido: %w", err)
		}
		duration = time.Duration(ms) * time.Millisecond
	}
	role := "sleep"
	if len(args) > 2 {
		role = args[2]
	}

	return heartbeatLoop(args[0], role, duration, nil)
}

func runTree(args []string) error {
	flags := flag.NewFlagSet("tree", flag.ContinueOnError)
	dir := flags.String("dir", "", "directorio de heartbeats")
	childDelayMS := flags.Int("child-delay-ms", 0, "espera antes de crear el hijo")
	childDurationMS := flags.Int("child-duration-ms", 0, "duración del hijo antes de salir voluntariamente")
	breakaway := flags.Bool("breakaway", false, "crear hijo con CREATE_BREAKAWAY_FROM_JOB en Windows")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if *dir == "" {
		return fmt.Errorf("tree requiere --dir")
	}
	if err := os.MkdirAll(*dir, 0o777); err != nil {
		return err
	}

	spawned := make(chan error, 1)
	go func() {
		if *childDelayMS > 0 {
			time.Sleep(time.Duration(*childDelayMS) * time.Millisecond)
		}
		spawned <- spawnTreeProcess("treechild", *dir, *breakaway, *childDurationMS, "parent")
	}()

	return heartbeatLoop(filepath.Join(*dir, "parent.hb"), "parent", 0, spawned)
}

func runTreeChild(args []string) error {
	flags := flag.NewFlagSet("treechild", flag.ContinueOnError)
	dir := flags.String("dir", "", "directorio de heartbeats")
	lifetimeMS := flags.Int("lifetime-ms", 0, "duración antes de salir voluntariamente")
	breakaway := flags.Bool("breakaway", false, "crear nieto con CREATE_BREAKAWAY_FROM_JOB en Windows")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if *dir == "" {
		return fmt.Errorf("treechild requiere --dir")
	}

	spawned := make(chan error, 1)
	go func() {
		spawned <- spawnTreeProcess("treegrandchild", *dir, *breakaway, 0, "child")
	}()

	return heartbeatLoop(filepath.Join(*dir, "child.hb"), "child", time.Duration(*lifetimeMS)*time.Millisecond, spawned)
}

func runTreeGrandchild(args []string) error {
	flags := flag.NewFlagSet("treegrandchild", flag.ContinueOnError)
	dir := flags.String("dir", "", "directorio de heartbeats")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if *dir == "" {
		return fmt.Errorf("treegrandchild requiere --dir")
	}

	return heartbeatLoop(filepath.Join(*dir, "grandchild.hb"), "grandchild", 0, nil)
}

func spawnTreeProcess(mode, dir string, breakaway bool, lifetimeMS int, parentRole string) error {
	self, err := os.Executable()
	if err != nil {
		return err
	}
	args := []string{mode, "--dir", dir}
	if lifetimeMS > 0 {
		args = append(args, "--lifetime-ms", strconv.Itoa(lifetimeMS))
	}
	if breakaway {
		args = append(args, "--breakaway")
	}
	cmd := exec.Command(self, args...)
	configureSpawn(cmd, breakaway)
	if err := cmd.Start(); err != nil {
		_ = os.WriteFile(filepath.Join(dir, "spawn-error-"+parentRole+".log"), []byte(err.Error()), 0o666)
		return err
	}

	return nil
}

func heartbeatLoop(path, role string, duration time.Duration, spawned <-chan error) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o777); err != nil {
		return err
	}
	started := time.Now()
	var spawnErr error
	for {
		if spawnErr == nil && spawned != nil {
			select {
			case err := <-spawned:
				spawnErr = err
			default:
			}
		}
		line := fmt.Sprintf("%d %d %s spawn_err=%v\n", time.Now().UnixNano(), os.Getpid(), role, spawnErr != nil)
		if err := appendLine(path, line); err != nil {
			return err
		}
		if duration > 0 && time.Since(started) >= duration {
			return nil
		}
		time.Sleep(20 * time.Millisecond)
	}
}

func appendLine(path, line string) error {
	file, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o666)
	if err != nil {
		return err
	}
	_, writeErr := file.WriteString(line)
	closeErr := file.Close()
	if writeErr != nil {
		return writeErr
	}

	return closeErr
}

func heartbeatCount(path string) int {
	data, err := os.ReadFile(path)
	if err != nil {
		return 0
	}

	return bytes.Count(data, []byte("\n"))
}

func waitHeartbeat(path string, count int, timeout time.Duration) bool {
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if heartbeatCount(path) >= count {
			return true
		}
		time.Sleep(15 * time.Millisecond)
	}

	return false
}

func heartbeatStopped(path string, window time.Duration) (bool, int, int) {
	before := heartbeatCount(path)
	time.Sleep(window)
	after := heartbeatCount(path)

	return after == before, before, after
}
