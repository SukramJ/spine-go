package spine

import (
	"sync"
	"testing"

	"github.com/enbility/spine-go/api"
	"github.com/enbility/spine-go/model"
	"github.com/stretchr/testify/require"
)

// Both devices subscribe and bind at the same time: the own request is added on
// the goroutine of the application, the one of the remote device on that of its
// connection. Every accepted entry has to be kept.
func TestManagers_ConcurrentChanges_KeepEveryEntry(t *testing.T) {
	const features, rounds = 8, 200
	types := []model.FeatureTypeType{
		model.FeatureTypeTypeAlarm, model.FeatureTypeTypeBill, model.FeatureTypeTypeDeviceDiagnosis, model.FeatureTypeTypeHvac,
		model.FeatureTypeTypeLoadControl, model.FeatureTypeTypeMeasurement, model.FeatureTypeTypeSetpoint, model.FeatureTypeTypeThreshold,
	}
	local := NewDeviceLocal("brand", "model", "serial", "code", "local",
		model.DeviceTypeTypeEnergyManagementSystem, model.NetworkManagementFeatureSetTypeSmart)
	entity := NewEntityLocal(local, model.EntityTypeTypeCEM, []model.AddressEntityType{1}, 0)
	local.AddEntity(entity)

	_ = local.SetupRemoteDevice("ski", &WriteMessageHandler{})
	remote := local.RemoteDeviceForSki("ski")
	address := model.AddressDeviceType("remote")
	remote.UpdateDevice(&model.NetworkManagementDeviceDescriptionDataType{DeviceAddress: &model.DeviceAddressType{Device: &address}})
	remoteEntity := NewEntityRemote(remote, model.EntityTypeTypeEVSE, []model.AddressEntityType{1})
	remoteEntity.Address().Device = &address
	remote.AddEntity(remoteEntity)

	var servers []api.FeatureLocalInterface
	var clients []api.FeatureRemoteInterface
	for i := range features {
		servers = append(servers, entity.GetOrAddFeature(types[i], model.RoleTypeServer))
		c := NewFeatureRemote(remoteEntity.NextFeatureId(), remoteEntity, types[i], model.RoleTypeClient)
		c.Address().Device = &address
		remoteEntity.AddFeature(c)
		clients = append(clients, c)
	}
	each := func(f func(i int) error) {
		var wg sync.WaitGroup
		errs := make([]error, features)
		start := make(chan struct{})
		for i := range features {
			wg.Add(1)
			go func() {
				defer wg.Done()
				<-start
				errs[i] = f(i)
			}()
		}
		close(start)
		wg.Wait()
		for _, err := range errs {
			require.NoError(t, err)
		}
	}
	subs, binds := local.SubscriptionManager(), local.BindingManager()
	for round := range rounds {
		each(func(i int) error {
			if err := subs.AddSubscription(remote, model.SubscriptionManagementRequestCallType{
				ClientAddress: clients[i].Address(), ServerAddress: servers[i].Address(),
			}); err != nil {
				return err
			}
			return binds.AddBinding(remote, model.BindingManagementRequestCallType{
				ClientAddress: clients[i].Address(), ServerAddress: servers[i].Address(),
			})
		})
		require.Len(t, subs.SubscriptionsForRemoteDevice(remote), features, "subscriptions in round %d", round)
		require.Len(t, binds.BindingsForRemoteDevice(remote), features, "bindings in round %d", round)
		each(func(i int) error {
			if err := subs.RemoveSubscription(remote, model.SubscriptionManagementDeleteCallType{
				ClientAddress: clients[i].Address(), ServerAddress: servers[i].Address(),
			}); err != nil {
				return err
			}
			return binds.RemoveBinding(remote, model.BindingManagementDeleteCallType{
				ClientAddress: clients[i].Address(), ServerAddress: servers[i].Address(),
			})
		})
		require.Empty(t, subs.SubscriptionsForRemoteDevice(remote), "subscriptions after round %d", round)
		require.Empty(t, binds.BindingsForRemoteDevice(remote), "bindings after round %d", round)
	}
}
