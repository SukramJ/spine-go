package spine

import (
	"testing"
	"time"

	"github.com/enbility/spine-go/api"
	"github.com/enbility/spine-go/model"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// approvals is a LoadControl server with two approval callbacks which the test
// answers itself, and a bound device.
func approvals(t *testing.T, timeout time.Duration) (api.FeatureLocalInterface, *guard, func() *api.Message) {
	t.Helper()
	local, limits := limitServer(t)
	msgs := make(chan *api.Message, 16)
	require.NoError(t, limits.AddWriteApprovalCallback(func(m *api.Message) { msgs <- m }))
	require.NoError(t, limits.AddWriteApprovalCallback(func(*api.Message) {}))
	limits.SetWriteApprovalTimeout(timeout)
	g := newGuard(t, local, "ski-a")
	g.discover("GUARD")
	require.Zero(t, g.result(g.bind("GUARD")))
	return limits, g, func() *api.Message {
		select {
		case m := <-msgs:
			return m
		case <-time.After(5 * time.Second):
			t.Fatal("no write to approve")
			return nil
		}
	}
}

// Approvals of one write don't touch those of another one that waits as well.
func TestApproveOrDenyWrite_OverlappingWrites(t *testing.T) {
	limits, g, next := approvals(t, time.Minute)
	first := g.write(limitWrite(0, 3000))
	msg1 := next()
	second := g.write(limitWrite(1, 2000))
	msg2 := next()

	limits.ApproveOrDenyWrite(msg1, model.ErrorType{})
	limits.ApproveOrDenyWrite(msg2, model.ErrorType{})
	assert.Equal(t, []float64{5000, 5000}, limitValues(limits), "one approval of two")
	limits.ApproveOrDenyWrite(msg1, model.ErrorType{})
	limits.ApproveOrDenyWrite(msg2, model.ErrorType{})

	assert.Equal(t, 0, g.result(first))
	assert.Equal(t, 0, g.result(second))
	assert.Equal(t, []float64{3000, 2000}, limitValues(limits))
}

// The approvals of a write that timed out don't count for a later one with the
// same msgCounter.
func TestApproveOrDenyWrite_TimeoutForgetsApprovals(t *testing.T) {
	limits, g, next := approvals(t, 50*time.Millisecond)
	first := g.write(limitWrite(0, 3000))
	limits.ApproveOrDenyWrite(next(), model.ErrorType{})
	require.Eventually(t, func() bool { return g.result(first) == 1 }, 5*time.Second, 5*time.Millisecond)

	limits.SetWriteApprovalTimeout(time.Minute)
	g.counter = first - 1
	g.write(limitWrite(0, 1000))
	msg := next()
	limits.ApproveOrDenyWrite(msg, model.ErrorType{})
	assert.Equal(t, []float64{5000, 5000}, limitValues(limits), "one approval of two")
	limits.ApproveOrDenyWrite(msg, model.ErrorType{})
	assert.Equal(t, []float64{1000, 5000}, limitValues(limits))
}

// Approvals and the end of a connection may come at the same time.
func TestApproveOrDenyWrite_WhileCachesAreCleaned(t *testing.T) {
	limits, g, next := approvals(t, time.Minute)
	for range 200 {
		g.write(limitWrite(0, 3000))
		msg := next()
		done := make(chan struct{})
		go func() {
			defer close(done)
			limits.CleanWriteApprovalCaches("ski-a")
		}()
		limits.ApproveOrDenyWrite(msg, model.ErrorType{})
		<-done
	}
}
