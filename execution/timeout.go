package execution

import (
	"time"

	"go.laravel.com/process"
)

func WithDomainTimeout(runner *process.Runner, timeout *time.Duration) *process.Runner {
	if timeout == nil {
		return runner.Timeout(0)
	}

	return runner.Timeout(*timeout)
}
