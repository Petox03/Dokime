//go:build !windows

package main

func runJobScenario(name, _, _ string) scenarioReport {
	return scenarioReport{
		Scenario: name,
		OK:       true,
		Skipped:  true,
		Details:  map[string]any{"reason": "Windows Job Objects no aplican en esta plataforma"},
	}
}

func runJobChildExitedScenario(_, _ string) scenarioReport {
	return scenarioReport{
		Scenario: "cancel-tree-child-exited-job",
		OK:       true,
		Skipped:  true,
		Details:  map[string]any{"reason": "Windows Job Objects no aplican en esta plataforma"},
	}
}
