package spine

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/enbility/spine-go/api"
	"github.com/enbility/spine-go/model"
	"github.com/enbility/spine-go/util"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	guardAddress = `"entity":[1],"feature":1`
	limitAddress = `{"device":"HEMS","entity":[1],"feature":1}`
	nodeAddress  = `{"device":"HEMS","entity":[0],"feature":0}`
)

// limitServer is a local device with one LoadControl server that has two limits.
func limitServer(t *testing.T) (*DeviceLocal, api.FeatureLocalInterface) {
	t.Helper()
	local := NewDeviceLocal("brand", "model", "serial", "code", "HEMS",
		model.DeviceTypeTypeEnergyManagementSystem, model.NetworkManagementFeatureSetTypeSmart)
	entity := NewEntityLocal(local, model.EntityTypeTypeCEM, []model.AddressEntityType{1}, 0)
	limits := entity.GetOrAddFeature(model.FeatureTypeTypeLoadControl, model.RoleTypeServer)
	limits.AddFunctionType(model.FunctionTypeLoadControlLimitListData, true, true)
	local.AddEntity(entity)
	require.Equal(t, model.AddressFeatureType(1), *limits.Address().Feature)

	var data []model.LoadControlLimitDataType
	for id := range model.LoadControlLimitIdType(2) {
		data = append(data, model.LoadControlLimitDataType{
			LimitId: util.Ptr(id), IsLimitChangeable: util.Ptr(true), IsLimitActive: util.Ptr(false),
			Value: model.NewScaledNumberType(5000),
		})
	}
	limits.SetData(model.FunctionTypeLoadControlLimitListData, &model.LoadControlLimitListDataType{LoadControlLimitData: data})
	return local, limits
}

func limitValues(f api.FeatureLocalInterface) []float64 {
	var res []float64
	for _, l := range f.DataCopy(model.FunctionTypeLoadControlLimitListData).(*model.LoadControlLimitListDataType).LoadControlLimitData {
		res = append(res, l.Value.GetValue())
	}
	return res
}

// guard is a remote device at message level.
type guard struct {
	t       *testing.T
	w       *WriteMessageHandler
	remote  *DeviceRemote
	counter int
}

func newGuard(t *testing.T, local *DeviceLocal, ski string) *guard {
	t.Helper()
	w := &WriteMessageHandler{}
	_ = local.SetupRemoteDevice(ski, w)
	return &guard{t: t, w: w, remote: local.RemoteDeviceForSki(ski).(*DeviceRemote)}
}

// send injects one message and returns its counter.
func (g *guard) send(class, from, to, cmd string) int {
	g.t.Helper()
	g.counter++
	g.raw(fmt.Sprintf(`"msgCounter":%d,`, g.counter), class, from, to, cmd)
	return g.counter
}

func (g *guard) raw(counter, class, from, to, cmd string) {
	g.t.Helper()
	msg := `{"datagram":{"header":{"specificationVersion":"1.3.0","addressSource":{` + from + `},"addressDestination":` + to + `,` +
		counter + `"cmdClassifier":"` + class + `","ackRequest":true},"payload":{"cmd":[` + cmd + `]}}}`
	_, err := g.remote.HandleSpineMesssage([]byte(msg))
	require.NoError(g.t, err, "the message is readable")
}

// answers are the error numbers of all results for a message.
func (g *guard) answers(counter int) []int {
	g.w.mux.Lock()
	defer g.w.mux.Unlock()
	var res []int
	for _, m := range g.w.sentMessages {
		var d model.Datagram
		if json.Unmarshal(m, &d) != nil {
			continue
		}
		ref := d.Datagram.Header.MsgCounterReference
		if ref != nil && int(*ref) == counter && d.Datagram.Payload.Cmd[0].ResultData != nil {
			res = append(res, int(*d.Datagram.Payload.Cmd[0].ResultData.ErrorNumber))
		}
	}
	return res
}

// result is the error number of the first answer to a message, -1 without one.
func (g *guard) result(counter int) int {
	if res := g.answers(counter); len(res) > 0 {
		return res[0]
	}
	return -1
}

func discovery(device string, features ...string) string {
	return `{"nodeManagementDetailedDiscoveryData":{"deviceInformation":{"description":{"deviceAddress":{"device":"` + device + `"}}},` +
		`"entityInformation":[{"description":{"entityAddress":{"entity":[0]},"entityType":"DeviceInformation"}},` +
		`{"description":{"entityAddress":{"entity":[1]},"entityType":"GridGuard","lastStateChange":"added"}}],` +
		`"featureInformation":[` + strings.Join(features, ",") + `]}}`
}

const (
	nodeFeature  = `{"description":{"featureAddress":{"entity":[0],"feature":0},"featureType":"NodeManagement","role":"special"}}`
	guardFeature = `{"description":{"featureAddress":{` + guardAddress + `},"featureType":"LoadControl","role":"client"}}`
)

func (g *guard) discover(device string) {
	g.t.Helper()
	g.send("reply", `"entity":[0],"feature":0`, nodeAddress, discovery(device, nodeFeature, guardFeature))
}

func (g *guard) call(name, element, client, server string) int {
	g.t.Helper()
	return g.send("call", `"entity":[0],"feature":0`, nodeAddress,
		`{"`+name+`":{"`+element+`":{"clientAddress":`+client+`,"serverAddress":`+server+`}}}`)
}

func (g *guard) bind(device string) int {
	g.t.Helper()
	return g.call("nodeManagementBindingRequestCall", "bindingRequest", `{"device":"`+device+`",`+guardAddress+`}`, limitAddress)
}

func limitWrite(id, watts int) string {
	return fmt.Sprintf(`{"function":"loadControlLimitListData","filter":[{"cmdControl":{"partial":{}}}],`+
		`"loadControlLimitListData":{"loadControlLimitData":[{"limitId":%d,"isLimitActive":true,"value":{"number":%d,"scale":0}}]}}`, id, watts)
}

func (g *guard) write(cmd string) int {
	g.t.Helper()
	return g.send("write", guardAddress, limitAddress, cmd)
}

// A write needs a msgCounter, as its result refers to it: without one it is not
// handed to the application and changes nothing.
func TestWrite_WithoutMsgCounter_IsRefused(t *testing.T) {
	for name, approval := range map[string]bool{"with approval": true, "without approval": false} {
		t.Run(name, func(t *testing.T) {
			local, limits := limitServer(t)
			called := make(chan struct{}, 1)
			if approval {
				require.NoError(t, limits.AddWriteApprovalCallback(func(*api.Message) { called <- struct{}{} }))
			}
			g := newGuard(t, local, "ski-a")
			g.discover("GUARD")
			require.Zero(t, g.result(g.bind("GUARD")))

			g.raw("", "write", guardAddress, limitAddress, limitWrite(0, 1000))
			select {
			case <-called:
				t.Error("the application was asked to approve the write")
			case <-time.After(100 * time.Millisecond):
			}
			assert.Equal(t, []float64{5000, 5000}, limitValues(limits))
		})
	}
}

// An application may answer any message it was given.
func TestApproveOrDenyWrite_IncompleteMessage(t *testing.T) {
	local, limits := limitServer(t)
	g := newGuard(t, local, "ski-a")
	for name, msg := range map[string]*api.Message{
		"no message":    nil,
		"no header":     {DeviceRemote: g.remote},
		"no msgCounter": {DeviceRemote: g.remote, RequestHeader: &model.HeaderType{}},
	} {
		t.Run(name, func(t *testing.T) {
			assert.NotPanics(t, func() { limits.ApproveOrDenyWrite(msg, model.ErrorType{}) })
		})
	}
}
