package spine

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/enbility/spine-go/model"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func lenientRemote(t *testing.T) (*DeviceRemote, *WriteMessageHandler) {
	t.Helper()
	local := NewDeviceLocal("brand", "model", "serial", "code", "HEMS",
		model.DeviceTypeTypeEnergyManagementSystem, model.NetworkManagementFeatureSetTypeSmart)
	w := &WriteMessageHandler{}
	_ = local.SetupRemoteDevice("eg-ski", w)
	return local.RemoteDeviceForSki("eg-ski").(*DeviceRemote), w
}

// results counts the result messages sent so far.
func results(w *WriteMessageHandler) int {
	n := 0
	for _, m := range w.sentMessages {
		if strings.Contains(string(m), `"cmdClassifier":"result"`) {
			n++
		}
	}
	return n
}

// An entity or feature that lacks a needed element is ignored, the remaining
// content of the reply is used, and no result is sent (TC_SPINE_COMP_003).
func TestDiscoveryReply_IncompleteDescriptionsAreIgnored(t *testing.T) {
	const (
		entity99  = `{"description":{"entityAddress":{"entity":[99]},"entityType":"unsupportedEntityType"}}`
		feature99 = `"featureAddress":{"entity":[99],"feature":99}`
	)
	for name, tc := range map[string]struct{ entity, feature string }{
		"no role":            {entity99, `{"description":{` + feature99 + `,"featureType":"unsupportedFeatureType"}}`},
		"no feature type":    {entity99, `{"description":{` + feature99 + `,"role":"client"}}`},
		"no feature number":  {entity99, `{"description":{"featureAddress":{"entity":[99]},"featureType":"Generic","role":"client"}}`},
		"no feature address": {entity99, `{"description":{"featureType":"Generic","role":"client"}}`},
		"no description":     {entity99, `{}`},
		"no entity type":     {`{"description":{"entityAddress":{"entity":[99]}}}`, `{"description":{` + feature99 + `,"featureType":"Generic","role":"client"}}`},
	} {
		t.Run(name, func(t *testing.T) {
			remote, w := lenientRemote(t)
			var msg map[string]any
			require.NoError(t, json.Unmarshal(loadFileData(t, rts001_discovery_reply_file), &msg))
			cmd := msg["datagram"].(map[string]any)["payload"].(map[string]any)["cmd"].([]any)[0].(map[string]any)
			data := cmd["nodeManagementDetailedDiscoveryData"].(map[string]any)
			for key, add := range map[string]string{"entityInformation": tc.entity, "featureInformation": tc.feature} {
				var v any
				require.NoError(t, json.Unmarshal([]byte(add), &v))
				data[key] = append(data[key].([]any), v)
			}
			b, err := json.Marshal(msg)
			require.NoError(t, err)

			require.NotPanics(t, func() { _, err = remote.HandleSpineMesssage(b) })
			assert.NoError(t, err)
			known := remote.Entity([]model.AddressEntityType{1})
			require.NotNil(t, known)
			assert.NotNil(t, remote.FeatureByEntityTypeAndRole(known, model.FeatureTypeTypeDeviceDiagnosis, model.RoleTypeServer))
			if unknown := remote.Entity([]model.AddressEntityType{99}); unknown != nil {
				assert.Empty(t, unknown.Features())
			}
			assert.Zero(t, results(w))
		})
	}
}

// A reply whose content fails a check is not answered with an error result,
// also when it asks for an acknowledgement (TC_SPINE_COMP_004); a failing read
// still is.
func TestInvalidReply_NoErrorResult(t *testing.T) {
	const head = `{"datagram":{"header":{"specificationVersion":"1.3.0","addressSource":{"device":"EG","entity":[0],"feature":0},` +
		`"addressDestination":{"device":"HEMS","entity":[0],"feature":0},"msgCounter":7,"msgCounterReference":1,"cmdClassifier":"`
	for name, tc := range map[string]struct {
		msg  string
		want int
	}{
		"reply without deviceInformation": {`reply","ackRequest":true},"payload":{"cmd":[{"nodeManagementDetailedDiscoveryData":{}}]}}}`, 0},
		"reply with a filter but no function": {`reply","ackRequest":true},"payload":{"cmd":[{"filter":[{"cmdControl":{"partial":{}}}],` +
			`"nodeManagementDetailedDiscoveryData":{}}]}}}`, 0},
		"read of an unknown function": {`read"},"payload":{"cmd":[{"noSuchFunction":{}}]}}}`, 1},
	} {
		t.Run(name, func(t *testing.T) {
			remote, w := lenientRemote(t)
			_, err := remote.HandleSpineMesssage([]byte(head + tc.msg))
			require.NoError(t, err) // the message was readable
			assert.Equal(t, tc.want, results(w))
		})
	}
}
