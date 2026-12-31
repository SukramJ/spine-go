package spine

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/enbility/spine-go/api"
	"github.com/enbility/spine-go/model"
	"github.com/enbility/spine-go/util"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// announce sends a discovery notify that adds entities, each with some features.
func (g *guard) announce(first, entities, features int) {
	g.t.Helper()
	var es, fs []string
	for e := first; e < first+entities; e++ {
		es = append(es, fmt.Sprintf(`{"description":{"entityAddress":{"entity":[%d]},"entityType":"EV","lastStateChange":"added"}}`, e))
		for f := range features {
			fs = append(fs, fmt.Sprintf(`{"description":{"featureAddress":{"entity":[%d],"feature":%d},"featureType":"LoadControl","role":"client"}}`, e, f+1))
		}
	}
	g.send("notify", `"entity":[0],"feature":0`, nodeAddress,
		`{"function":"nodeManagementDetailedDiscoveryData","filter":[{"cmdControl":{"partial":{}}}],"nodeManagementDetailedDiscoveryData":{`+
			`"entityInformation":[`+strings.Join(es, ",")+`],"featureInformation":[`+strings.Join(fs, ",")+`]}}`)
}

func (g *guard) features() int {
	res := 0
	for _, e := range g.remote.Entities() {
		res += len(e.Features())
	}
	return res
}

func TestRemoteLimits_Entities(t *testing.T) {
	local, _ := limitServer(t)
	g := newGuard(t, local, "ski-a")
	g.discover("GUARD")

	g.announce(2, maxRemoteEntities-2, 0)
	require.Len(t, g.remote.Entities(), maxRemoteEntities)
	known := g.remote.Entities()
	g.announce(1000, 3, 1)
	assert.True(t, slices.Equal(known, g.remote.Entities()), "a further one is ignored, the known ones stay")

	// a known one is still updated, and removing one makes room
	g.announce(2, 1, 1)
	assert.Len(t, g.remote.Entity([]model.AddressEntityType{2}).Features(), 1)
	require.NotNil(t, g.remote.RemoveEntityByAddress([]model.AddressEntityType{2}))
	g.announce(1000, 1, 1)
	assert.NotNil(t, g.remote.Entity([]model.AddressEntityType{1000}))
}

func TestRemoteLimits_Features(t *testing.T) {
	local, _ := limitServer(t)
	g := newGuard(t, local, "ski-a")
	g.discover("GUARD")
	require.Equal(t, 2, g.features())

	g.announce(2, 2, maxRemoteFeatures/2-2)
	require.Equal(t, maxRemoteFeatures-2, g.features())
	g.announce(4, 1, 3)
	assert.Len(t, g.remote.Entity([]model.AddressEntityType{4}).Features(), 2)
	g.announce(5, 1, 1)
	assert.Empty(t, g.remote.Entity([]model.AddressEntityType{5}).Features())

	// a repeated discovery keeps what is known
	node, client := g.remote.Entities()[0].Features()[0], g.remote.Entity([]model.AddressEntityType{1}).Features()[0]
	g.discover("GUARD")
	assert.Same(t, node, g.remote.Entities()[0].Features()[0])
	assert.Same(t, client, g.remote.Entity([]model.AddressEntityType{1}).Features()[0])
	assert.Equal(t, maxRemoteFeatures, g.features())
	assert.Zero(t, g.result(g.bind("GUARD")))
}

// peers is a device with one more feature than entries are allowed.
func peers(t *testing.T, role model.RoleType) (*DeviceLocal, api.FeatureLocalInterface, *guard, func(i int) string) {
	t.Helper()
	local, limits := limitServer(t)
	g := newGuard(t, local, "ski-a")
	g.discover("GUARD")
	entity := g.remote.Entity([]model.AddressEntityType{1})
	for i := range maxRemoteFeatures + 1 {
		entity.AddFeature(NewFeatureRemote(uint(i+10), entity, model.FeatureTypeTypeLoadControl, role))
	}
	return local, limits, g, func(i int) string {
		return fmt.Sprintf(`{"device":"GUARD","entity":[1],"feature":%d}`, i+10)
	}
}

func TestRemoteLimits_Subscriptions(t *testing.T) {
	local, limits, g, address := peers(t, model.RoleTypeClient)
	subscribe := func(i int) int {
		return g.result(g.call("nodeManagementSubscriptionRequestCall", "subscriptionRequest", address(i), limitAddress))
	}
	for i := range maxRemoteSubscriptions {
		require.NoError(t, local.SubscriptionManager().AddSubscription(g.remote, model.SubscriptionManagementRequestCallType{
			ClientAddress: featureAddressType(uint(i+10), g.remote.Entity([]model.AddressEntityType{1}).Address()), ServerAddress: limits.Address(),
		}))
	}

	assert.Equal(t, 1, subscribe(maxRemoteSubscriptions), "one too many")
	assert.Equal(t, 0, subscribe(0), "exists already")
	assert.Len(t, local.SubscriptionManager().SubscriptionsForRemoteDevice(g.remote), maxRemoteSubscriptions)

	// another device has its own limit
	other := newGuard(t, local, "ski-b")
	other.discover("OTHER")
	assert.Zero(t, other.result(other.call("nodeManagementSubscriptionRequestCall", "subscriptionRequest",
		`{"device":"OTHER",`+guardAddress+`}`, limitAddress)))
}

func TestRemoteLimits_Bindings(t *testing.T) {
	local, _, g, _ := peers(t, model.RoleTypeServer)
	entity := local.Entity([]model.AddressEntityType{1})
	client := entity.GetOrAddFeature(model.FeatureTypeTypeLoadControl, model.RoleTypeClient)
	bind := func(i int) error {
		return local.BindingManager().AddBinding(g.remote, model.BindingManagementRequestCallType{
			ClientAddress: client.Address(), ServerAddress: &model.FeatureAddressType{
				Device: g.remote.Address(), Entity: []model.AddressEntityType{1}, Feature: util.Ptr(model.AddressFeatureType(i + 10))},
		})
	}
	for i := range maxRemoteBindings {
		require.NoError(t, bind(i))
	}
	assert.Error(t, bind(maxRemoteBindings), "one too many")
	assert.NoError(t, bind(0), "exists already")
	assert.Len(t, local.BindingManager().BindingsForRemoteDevice(g.remote), maxRemoteBindings)
}
