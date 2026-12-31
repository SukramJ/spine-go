package spine

import (
	"sync"
	"testing"

	"github.com/enbility/spine-go/model"
	"github.com/enbility/spine-go/util"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// A device may repeat its discovery while the application reads its features.
func TestFeatureRemote_ReadWhileDiscoveryIsRepeated(t *testing.T) {
	const feature = `{"description":{"featureAddress":{` + guardAddress + `},"featureType":"LoadControl","role":"client","description":"x",` +
		`"maxResponseDelay":"PT10S","supportedFunction":[{"function":"loadControlLimitListData","possibleOperations":{"read":{}}},` +
		`{"function":"loadControlLimitDescriptionListData","possibleOperations":{"read":{}}}]}}`
	local, _ := limitServer(t)
	g := newGuard(t, local, "ski-a")
	reply := func() {
		g.send("reply", `"entity":[0],"feature":0`, nodeAddress, discovery("GUARD", nodeFeature, feature))
	}
	reply()
	f := g.remote.Entity([]model.AddressEntityType{1}).Features()[0]

	stop := make(chan struct{})
	var wg sync.WaitGroup
	wg.Go(func() {
		for {
			select {
			case <-stop:
				return
			default:
			}
			assert.Len(t, f.Operations(), 2)
			assert.NotNil(t, f.Description())
			_ = f.MaxResponseDelayDuration()
		}
	})
	for range 200 {
		reply()
	}
	close(stop)
	wg.Wait()
	require.Same(t, f, g.remote.Entity([]model.AddressEntityType{1}).Features()[0])
}

// The operations given to a reader are not changed afterwards.
func TestFeatureLocal_AddFunctionTypeWhileReading(t *testing.T) {
	_, limits := limitServer(t)
	before := limits.Operations()
	limits.AddFunctionType(model.FunctionTypeLoadControlLimitDescriptionListData, true, false)
	assert.Len(t, before, 1)
	assert.Len(t, limits.Operations(), 2)
	assert.Len(t, limits.Functions(), 2)
}

// An entry without a function name says nothing, the others count.
func TestFeatureRemote_SetOperationsWithoutFunction(t *testing.T) {
	local, _ := limitServer(t)
	g := newGuard(t, local, "ski-a")
	g.discover("GUARD")
	f := g.remote.Entity([]model.AddressEntityType{1}).Features()[0]
	possible := &model.PossibleOperationsType{Read: &model.PossibleOperationsReadType{}}
	assert.NotPanics(t, func() {
		f.SetOperations([]model.FunctionPropertyType{
			{PossibleOperations: possible},
			{Function: util.Ptr(model.FunctionTypeLoadControlLimitListData), PossibleOperations: possible},
		})
	})
	assert.Len(t, f.Operations(), 1)
}
