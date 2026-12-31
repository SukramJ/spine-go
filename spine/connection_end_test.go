package spine

import (
	"sync"
	"testing"
	"time"

	"github.com/enbility/spine-go/api"
	"github.com/enbility/spine-go/model"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// within fails the test if f does not return in time.
func within(t *testing.T, what string, f func()) {
	t.Helper()
	done := make(chan struct{})
	go func() {
		defer close(done)
		f()
	}()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatalf("%s does not return", what)
	}
}

// endOnWrite makes the next message find its connection closed: SHIP then removes
// the device before the call that sends the message returns.
func (g *guard) endOnWrite(local *DeviceLocal) {
	ski := g.remote.Ski()
	g.w.mux.Lock()
	defer g.w.mux.Unlock()
	var once sync.Once
	g.w.onWrite = func() {
		once.Do(func() {
			done := make(chan struct{})
			go func() {
				defer close(done)
				local.RemoveRemoteDeviceConnection(ski)
			}()
			<-done
		})
	}
}

// The connection of a device may end while the result of its write is sent.
func TestApproveOrDenyWrite_ConnectionEndsWhileAnswering(t *testing.T) {
	for name, tc := range map[string]struct {
		verdict model.ErrorType
		values  []float64
	}{
		"approved": {model.ErrorType{}, []float64{3000, 5000}},
		"denied":   {*model.NewErrorType(model.ErrorNumberTypeCommandRejected, "no"), []float64{5000, 5000}},
	} {
		t.Run(name, func(t *testing.T) {
			local, limits := limitServer(t)
			msgs := make(chan *api.Message, 2)
			require.NoError(t, limits.AddWriteApprovalCallback(func(m *api.Message) { msgs <- m }))
			g := newGuard(t, local, "ski-a")
			g.discover("GUARD")
			require.Zero(t, g.result(g.bind("GUARD")))
			g.write(limitWrite(0, 3000))

			g.endOnWrite(local)
			within(t, "ApproveOrDenyWrite", func() { limits.ApproveOrDenyWrite(<-msgs, tc.verdict) })
			assert.Equal(t, tc.values, limitValues(limits))
			assert.Nil(t, local.RemoteDeviceForSki("ski-a"))

			// the device comes back and its next write is answered
			within(t, "the next write", func() {
				g = newGuard(t, local, "ski-a")
				g.discover("GUARD")
				assert.Zero(t, g.result(g.bind("GUARD")))
				counter := g.write(limitWrite(1, 1000))
				limits.ApproveOrDenyWrite(<-msgs, model.ErrorType{})
				assert.Zero(t, g.result(counter))
			})
		})
	}
}

// Verdicts, the timeout and the end of the connection may meet: a write is
// answered at most once, and stored if and only if it was answered with success.
func TestApproveOrDenyWrite_OneAnswer(t *testing.T) {
	local, limits := limitServer(t)
	msgs := make(chan *api.Message, 1)
	require.NoError(t, limits.AddWriteApprovalCallback(func(m *api.Message) { msgs <- m }))
	g := newGuard(t, local, "ski-a")
	g.discover("GUARD")
	require.Zero(t, g.result(g.bind("GUARD")))

	const timeout = 2 * time.Millisecond
	limits.SetWriteApprovalTimeout(timeout)
	stored := 5000.0
	for i := range 300 {
		counter := g.write(limitWrite(0, i))
		msg := <-msgs
		var wg sync.WaitGroup
		for _, f := range []func(){
			func() { limits.ApproveOrDenyWrite(msg, model.ErrorType{}) },
			func() {
				limits.ApproveOrDenyWrite(msg, *model.NewErrorType(model.ErrorNumberTypeCommandRejected, "no"))
			},
			func() {
				if i%2 == 0 {
					limits.CleanWriteApprovalCaches("ski-a")
				}
			},
		} {
			wg.Go(func() {
				time.Sleep(time.Duration(i%4) * timeout / 3)
				f()
			})
		}
		within(t, "the race for one write", wg.Wait)
		time.Sleep(timeout)

		answers := g.answers(counter)
		require.LessOrEqual(t, len(answers), 1)
		if len(answers) == 1 && answers[0] == 0 {
			stored = float64(i)
		}
		require.Equal(t, stored, limitValues(limits)[0])
	}
}
