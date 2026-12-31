package spine

// Limits on what is kept for one remote device while it is connected. What it
// announces and asks for stays in memory until it disconnects, and each further
// entry makes looking up the others slower.
//
// The numbers are a choice of this library. The discoveries in testdata have up to
// 3 entities, 11 features and 10 features on one entity. The limits leave room for a
// device that represents many others, such as an energy manager with its charging
// points and vehicles.
const (
	// entities, including entity 0
	maxRemoteEntities = 256

	// features of all entities together. An entity with one feature of each of the
	// 32 feature types as client and as server has 64, so this is enough for 16 such
	// entities, or for a hundred with 10 features each.
	maxRemoteFeatures = 1024

	// subscriptions, and as many bindings, of either direction: one for each feature
	// the device may have
	maxRemoteSubscriptions = maxRemoteFeatures
	maxRemoteBindings      = maxRemoteFeatures
)
