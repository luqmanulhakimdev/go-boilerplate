package scheduler

import (
	"context"
	"sync/atomic"
	"testing"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"go-template/pkg/header"
	"go-template/pkg/metrics"
)

func TestSchedulerRunsJobWithCorrelationID(t *testing.T) {
	reg := prometheus.NewRegistry()
	m := metrics.New(reg, "test_sched")
	s := New(m)

	var runs atomic.Int32
	var gotCID atomic.Value

	err := s.Register("fast-job", "@every 1s", func(ctx context.Context) error {
		runs.Add(1)
		gotCID.Store(header.GetCorrelationID(ctx))
		return nil
	})
	require.NoError(t, err)

	s.Start()
	require.Eventually(t, func() bool {
		return runs.Load() >= 1
	}, 3*time.Second, 100*time.Millisecond)

	cid, _ := gotCID.Load().(string)
	assert.NotEmpty(t, cid)

	stopCtx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	s.Stop(stopCtx)
}
