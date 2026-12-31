package spine

import (
	"testing"

	"github.com/enbility/spine-go/api"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// The connection of a device may end while the requests that follow its discovery
// are sent. Events of other devices are published all the same.
func TestPublish_ConnectionEndsWhileHandling(t *testing.T) {
	local, _ := limitServer(t)
	g := newGuard(t, local, "ski-a")
	g.endOnWrite(local)

	within(t, "the discovery reply", func() { g.discover("GUARD") })
	assert.Nil(t, local.RemoteDeviceForSki("ski-a"))
	within(t, "the discovery reply of another device", func() {
		newGuard(t, local, "ski-b").discover("OTHER")
	})
}

type eventFunc struct{ f func(api.EventPayload) }

func (h *eventFunc) HandleEvent(p api.EventPayload) { h.f(p) }

// A core handler may cause another event, and has run before Publish returns.
func TestPublish_WithinCoreHandler(t *testing.T) {
	r := newEvents()
	var got []string
	h := &eventFunc{}
	h.f = func(p api.EventPayload) {
		if p.Ski == "outer" {
			r.Publish(api.EventPayload{Ski: "inner"})
		}
		got = append(got, p.Ski)
	}
	require.NoError(t, r.subscribe(api.EventHandlerLevelCore, h))
	within(t, "Publish", func() { r.Publish(api.EventPayload{Ski: "outer"}) })
	assert.Equal(t, []string{"inner", "outer"}, got)
}
