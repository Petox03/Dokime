//go:build unix

package main

import "os/exec"

func configureSpawn(*exec.Cmd, bool) {}
