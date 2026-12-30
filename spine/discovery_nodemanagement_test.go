package spine

import (
	"strings"
	"testing"

	"github.com/enbility/spine-go/model"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// NodeManagement carries the connection: it stays known whatever a discovery
// message lists.
func TestDiscovery_KeepsNodeManagement(t *testing.T) {
	const from = `"entity":[0],"feature":0`
	usecases := `{"nodeManagementUseCaseData":{"useCaseInformation":[{"actor":"EnergyGuard"}]}}`
	for name, msg := range map[string]struct{ class, cmd string }{
		"reply without the feature":        {"reply", discovery("GUARD", guardFeature)},
		"reply with an incomplete feature": {"reply", discovery("GUARD", strings.Replace(nodeFeature, `,"role":"special"`, "", 1), guardFeature)},
		"reply with another feature in its place": {
			"reply",
			discovery("GUARD", strings.Replace(nodeFeature, "NodeManagement", "Generic", 1), guardFeature),
		},
		"full notify without the entity": {"notify", `{"nodeManagementDetailedDiscoveryData":{"entityInformation":[` +
			`{"description":{"entityAddress":{"entity":[1]},"entityType":"GridGuard"}}]}}`},
		"notify that removes the entity": {"notify", `{"function":"nodeManagementDetailedDiscoveryData","filter":[{"cmdControl":{"partial":{}}}],` +
			`"nodeManagementDetailedDiscoveryData":{"entityInformation":[{"description":{"entityAddress":{"entity":[0]},"lastStateChange":"removed"}}]}}`},
	} {
		t.Run(name, func(t *testing.T) {
			local, _ := limitServer(t)
			g := newGuard(t, local, "ski-a")
			if msg.class == "notify" {
				g.discover("GUARD")
			}
			g.send(msg.class, from, nodeAddress, msg.cmd)
			require.NotPanics(t, func() { g.remote.UseCases() })
			assert.NotNil(t, g.remote.Entity([]model.AddressEntityType{1}), "the remaining content is used")

			g.send("notify", from, nodeAddress, usecases)
			assert.Len(t, g.remote.UseCases(), 1)
			require.NotNil(t, local.remoteNodeManagementFeature(g.remote))
			assert.Equal(t, "GUARD", string(*local.remoteNodeManagementFeature(g.remote).Address().Device))
		})
	}
}

func TestUseCases_WithoutNodeManagement(t *testing.T) {
	remote, _ := lenientRemote(t)
	remote.Entity(DeviceInformationAddressEntity).RemoveAllFeatures()
	assert.NotPanics(t, func() { assert.Nil(t, remote.UseCases()) })
	remote.RemoveEntityByAddress(DeviceInformationAddressEntity)
	assert.NotPanics(t, func() { assert.Nil(t, remote.UseCases()) })
}
