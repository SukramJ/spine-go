package spine

import (
	"testing"

	"github.com/enbility/spine-go/model"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// A refused write leaves the stored limits as they were, and later writes work.
func TestWrite_RefusedDeleteFilter_KeepsLimits(t *testing.T) {
	for _, element := range []string{"limitId", "isLimitChangeable"} {
		t.Run(element, func(t *testing.T) {
			local, limits := limitServer(t)
			g := newGuard(t, local, "ski-a")
			g.discover("GUARD")
			require.Zero(t, g.result(g.bind("GUARD")))
			before := limits.DataCopy(model.FunctionTypeLoadControlLimitListData)

			const selector = `"loadControlLimitListDataSelectors":{"limitId":0}`
			del := g.write(`{"function":"loadControlLimitListData","filter":[{"cmdControl":{"delete":{}},` + selector +
				`,"loadControlLimitDataElements":{"` + element + `":{}}},{"cmdControl":{"partial":{}}}],` +
				`"loadControlLimitListData":{"loadControlLimitData":[{"limitId":0,"isLimitActive":true}]}}`)
			assert.Equal(t, 1, g.result(del))
			assert.Equal(t, before, limits.DataCopy(model.FunctionTypeLoadControlLimitListData))

			next := g.write(`{"function":"loadControlLimitListData","filter":[{"cmdControl":{"partial":{}},` + selector + `}],` +
				`"loadControlLimitListData":{"loadControlLimitData":[{"value":{"number":1000,"scale":0}}]}}`)
			assert.Equal(t, 0, g.result(next))
			assert.Equal(t, []float64{1000, 5000}, limitValues(limits))
		})
	}
}
