package background

import (
	"context"
	"testing"
	"time"

	"linked-clone/pkg/auth"
	"linked-clone/pkg/logger"

	"github.com/stretchr/testify/assert"
)

type slowCleanup struct {
	auth.JWTService
	started chan struct{}
	release chan struct{}
}

func (s *slowCleanup) CleanupExpiredSessions(context.Context) error {
	close(s.started)
	<-s.release
	return nil
}

func TestStopWaitsForARunningCleanup(t *testing.T) {
	job := &slowCleanup{started: make(chan struct{}), release: make(chan struct{})}
	service := NewSessionCleanupService(job, logger.NewStructuredLogger())
	service.Start(context.Background())
	<-job.started

	stopped := make(chan struct{})
	go func() {
		service.Stop()
		close(stopped)
	}()

	select {
	case <-stopped:
		assert.Fail(t, "Stop returned while a cleanup was still running")
	case <-time.After(100 * time.Millisecond):
	}

	close(job.release)
	select {
	case <-stopped:
	case <-time.After(3 * time.Second):
		assert.FailNow(t, "Stop deadlocked with the running cleanup")
	}
	assert.False(t, service.IsRunning())
}
