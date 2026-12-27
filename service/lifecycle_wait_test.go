package service_test

import (
	"context"
	"testing"
	"time"

	"go.containerssh.io/containerssh/service"
)

func TestLifecycleUsableAfterWaitReturns(t *testing.T) {
	tests := []struct {
		name  string
		crash bool
	}{
		{name: "stopped"},
		{name: "crashed", crash: true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			s := newTestService("Test service")
			l := service.NewLifecycle(s)
			running := make(chan struct{})
			l.OnRunning(func(service.Service, service.Lifecycle) { close(running) })
			exited := make(chan struct{})
			go func() {
				defer close(exited)
				_ = l.Run()
			}()
			<-running
			if tc.crash {
				s.crash <- true
				<-exited
			} else {
				l.Stop(context.Background())
			}

			done := make(chan struct{})
			go func() {
				defer close(done)
				_ = l.Wait()
				_ = l.Wait()
				l.Stop(context.Background())
				_ = l.State()
			}()
			select {
			case <-done:
			case <-time.After(5 * time.Second):
				t.Fatal("the lifecycle blocked after Wait returned")
			}
		})
	}
}
