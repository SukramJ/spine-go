package spine

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// A binding or subscription belongs to the device that asked for it.
func TestManagers_EntriesBelongToTheirDevice(t *testing.T) {
	const a = `{"device":"GUARD",` + guardAddress + `}`
	for _, tc := range []struct {
		kind, add, addElement, del, delElement string
	}{
		{"binding", "nodeManagementBindingRequestCall", "bindingRequest", "nodeManagementBindingDeleteCall", "bindingDelete"},
		{"subscription", "nodeManagementSubscriptionRequestCall", "subscriptionRequest", "nodeManagementSubscriptionDeleteCall", "subscriptionDelete"},
	} {
		t.Run(tc.kind, func(t *testing.T) {
			local, limits := limitServer(t)
			count := func() int {
				if tc.kind == "binding" {
					return len(local.BindingManager().BindingsForFeatureAddress(*limits.Address()))
				}
				return len(local.SubscriptionManager().SubscriptionsForFeatureAddress(*limits.Address()))
			}
			first, other := newGuard(t, local, "ski-a"), newGuard(t, local, "ski-b")
			first.discover("GUARD")
			other.discover("OTHER")
			require.Zero(t, first.result(first.call(tc.add, tc.addElement, a, limitAddress)))
			require.Equal(t, 1, count())

			assert.Equal(t, 1, other.result(other.call(tc.add, tc.addElement, a, limitAddress)), "request for another device")
			for name, client := range map[string]string{
				"feature": a, "entity": `{"device":"GUARD","entity":[1]}`, "device": `{"device":"GUARD"}`,
			} {
				server := map[string]string{
					"feature": limitAddress, "entity": `{"device":"HEMS","entity":[1]}`, "device": `{"device":"HEMS"}`,
				}[name]
				assert.Equal(t, 1, other.result(other.call(tc.del, tc.delElement, client, server)), "delete by %s", name)
				assert.Equal(t, 1, count(), "delete by %s", name)
			}

			for range 2 { // a repeated delete is a success as well
				assert.Zero(t, first.result(first.call(tc.del, tc.delElement, a, limitAddress)))
				assert.Zero(t, count())
			}
		})
	}
}

// A device address belongs to one connected device: a second one that announces
// it is not discovered, so it gets no access to the entries of the first.
func TestDiscovery_DeviceAddressInUse(t *testing.T) {
	notify := `{"function":"nodeManagementDetailedDiscoveryData","filter":[{"cmdControl":{"partial":{}}}],` +
		discovery("GUARD", guardFeature)[1:]
	for name, announce := range map[string]func(*guard){
		"in the reply":             func(g *guard) { g.discover("GUARD") },
		"in a notify":              func(g *guard) { g.send("notify", `"entity":[0],"feature":0`, nodeAddress, notify) },
		"in a later reply":         func(g *guard) { g.discover("OTHER"); g.discover("GUARD") },
		"address of the local one": func(g *guard) { g.discover("HEMS") },
	} {
		t.Run(name, func(t *testing.T) {
			local, limits := limitServer(t)
			first, other := newGuard(t, local, "ski-a"), newGuard(t, local, "ski-b")
			first.discover("GUARD")
			require.Zero(t, first.result(first.bind("GUARD")))

			announce(other)
			if address := other.remote.Address(); address != nil {
				assert.Equal(t, "OTHER", string(*address))
			}
			other.write(limitWrite(0, 1000))
			assert.Equal(t, []float64{5000, 5000}, limitValues(limits))

			local.RemoveRemoteDeviceConnection("ski-b")
			assert.Len(t, local.BindingManager().BindingsForFeatureAddress(*limits.Address()), 1)
			assert.Zero(t, first.result(first.write(limitWrite(0, 3000))))
			assert.Equal(t, []float64{3000, 5000}, limitValues(limits))

			// free again once the first one is gone
			local.RemoveRemoteDeviceConnection("ski-a")
			next := newGuard(t, local, "ski-c")
			next.discover("GUARD")
			assert.Equal(t, "GUARD", string(*next.remote.Address()))
			assert.Equal(t, 9, next.result(next.write(limitWrite(0, 1000))), "no binding of its own")
			assert.Zero(t, next.result(next.bind("GUARD")))
		})
	}
}

// A repeated reply of the same device keeps its address and its binding.
func TestDiscovery_RepeatedReply(t *testing.T) {
	local, limits := limitServer(t)
	g := newGuard(t, local, "ski-a")
	g.discover("GUARD")
	require.Zero(t, g.result(g.bind("GUARD")))
	g.discover("GUARD")
	g.discover("RENAMED")
	assert.Equal(t, "GUARD", string(*g.remote.Address()))
	assert.Zero(t, g.result(g.write(limitWrite(0, 3000))))
	assert.Equal(t, []float64{3000, 5000}, limitValues(limits))
}
