package docker //nolint:testpackage

import (
	"context"
	"sync"
	"testing"

	"go.containerssh.io/containerssh/log"
)

func TestCreateExecReleasesLockWhenShuttingDown(t *testing.T) {
	c := &dockerV20Container{
		logger:       log.NewTestLogger(t),
		lock:         &sync.Mutex{},
		wg:           &sync.WaitGroup{},
		shuttingDown: true,
	}
	if _, err := c.createExec(context.Background(), []string{"/bin/sh"}, nil, false); err == nil {
		t.Fatal("createExec() succeeded on a container that is shutting down")
	}
	if !c.lock.TryLock() {
		t.Fatal("createExec() returned with the container lock held")
	}
}

func TestSignalReleasesLockWhenContainerIsShutDown(t *testing.T) {
	e := &dockerV20Exec{
		container: &dockerV20Container{
			logger:   log.NewTestLogger(t),
			lock:     &sync.Mutex{},
			wg:       &sync.WaitGroup{},
			shutdown: true,
		},
		logger: log.NewTestLogger(t),
		lock:   &sync.Mutex{},
		pid:    42,
	}
	if err := e.signal(context.Background(), "TERM"); err == nil {
		t.Fatal("signal() succeeded on a container that is shut down")
	}
	if !e.lock.TryLock() {
		t.Fatal("signal() returned with the exec lock held")
	}
}
