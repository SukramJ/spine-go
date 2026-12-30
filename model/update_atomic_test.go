package model

import (
	"testing"

	"github.com/enbility/spine-go/util"
	"github.com/stretchr/testify/assert"
)

func twoLimits() []LoadControlLimitDataType {
	return []LoadControlLimitDataType{
		{LimitId: util.Ptr(LoadControlLimitIdType(0)), IsLimitChangeable: util.Ptr(true), Value: NewScaledNumberType(5000)},
		{LimitId: util.Ptr(LoadControlLimitIdType(1)), IsLimitChangeable: util.Ptr(false), Value: NewScaledNumberType(5000)},
	}
}

func deleteFilter(selector *LoadControlLimitListDataSelectorsType, elements LoadControlLimitDataElementsType) *FilterType {
	return &FilterType{
		CmdControl:                        &CmdControlType{Delete: &ElementTagType{}},
		LoadControlLimitListDataSelectors: selector,
		LoadControlLimitDataElements:      &elements,
	}
}

// The given list stays as it is, whether the update succeeds or not: the caller
// decides whether to store the result.
func TestUpdateList_LeavesTheGivenListUnchanged(t *testing.T) {
	fct := FunctionTypeLoadControlLimitListData
	id0 := &LoadControlLimitListDataSelectorsType{LimitId: util.Ptr(LoadControlLimitIdType(0))}
	selected := NewFilterTypePartial()
	selected.LoadControlLimitListDataSelectors = id0
	value := []LoadControlLimitDataType{{Value: NewScaledNumberType(1000)}}

	for name, tc := range map[string]struct {
		data            []LoadControlLimitDataType
		partial, delete *FilterType
		remote, success bool
	}{
		"delete of a field, then a refused merge": {
			[]LoadControlLimitDataType{{LimitId: util.Ptr(LoadControlLimitIdType(7)), IsLimitActive: util.Ptr(true)}},
			NewFilterTypePartial(), deleteFilter(id0, LoadControlLimitDataElementsType{Value: &ScaledNumberElementsType{}}), true, false,
		},
		"delete of a field in every entry": {
			nil, NewFilterTypePartial(), deleteFilter(nil, LoadControlLimitDataElementsType{Value: &ScaledNumberElementsType{}}), true, false,
		},
		"data for every entry":   {value, NewFilterTypePartial(), nil, true, false},
		"data for one entry":     {value, selected, nil, true, true},
		"no data for the entry":  {nil, selected, nil, true, true},
		"local delete of the id": {nil, nil, deleteFilter(id0, LoadControlLimitDataElementsType{LimitId: &ElementTagType{}}), false, true},
	} {
		t.Run(name, func(t *testing.T) {
			existing := twoLimits()
			assert.NotPanics(t, func() {
				_, success := UpdateList(tc.remote, existing, tc.data, tc.partial, tc.delete, &fct)
				assert.Equal(t, tc.success, success)
			})
			assert.Equal(t, twoLimits(), existing)
		})
	}
}

// A remote device can't delete the fields which identify an entry or tell
// whether it may be written.
func TestUpdateList_RemoteDeleteOfProtectedFields(t *testing.T) {
	fct := FunctionTypeLoadControlLimitListData
	id0 := &LoadControlLimitListDataSelectorsType{LimitId: util.Ptr(LoadControlLimitIdType(0))}
	for name, elements := range map[string]LoadControlLimitDataElementsType{
		"key":        {LimitId: &ElementTagType{}},
		"writecheck": {IsLimitChangeable: &ElementTagType{}},
		"beside an allowed one": {
			LimitId: &ElementTagType{}, TimePeriod: &TimePeriodElementsType{},
		},
	} {
		t.Run(name, func(t *testing.T) {
			_, success := UpdateList(true, twoLimits()[:1], nil, nil, deleteFilter(id0, elements), &fct)
			assert.False(t, success)
			_, success = UpdateList(false, twoLimits(), nil, nil, deleteFilter(id0, elements), &fct)
			assert.True(t, success, "a local update may")
		})
	}
	_, success := UpdateList(true, twoLimits()[:1], nil, nil,
		deleteFilter(id0, LoadControlLimitDataElementsType{TimePeriod: &TimePeriodElementsType{}}), &fct)
	assert.True(t, success, "other fields can be deleted")
}

func TestSelectorMatch_AnyFieldKind(t *testing.T) {
	limit := &FilterData{Selector: &LoadControlLimitListDataSelectorsType{LimitId: util.Ptr(LoadControlLimitIdType(0))}}
	address := func(id AddressFeatureType) *FeatureAddressType {
		return &FeatureAddressType{Entity: []AddressEntityType{1}, Feature: &id}
	}
	binding := &FilterData{Selector: &BindingManagementEntryListDataSelectorsType{ClientAddress: address(1)}}
	usecase := &FilterData{Selector: &UseCaseInformationListDataSelectorsType{UseCaseSupport: &UseCaseSupportSelectorsType{}}}

	for name, tc := range map[string]struct {
		filter *FilterData
		item   any
		want   bool
	}{
		"same id":          {limit, &LoadControlLimitDataType{LimitId: util.Ptr(LoadControlLimitIdType(0))}, true},
		"other id":         {limit, &LoadControlLimitDataType{LimitId: util.Ptr(LoadControlLimitIdType(1))}, false},
		"no id":            {limit, &LoadControlLimitDataType{}, false},
		"same address":     {binding, &BindingManagementEntryDataType{ClientAddress: address(1)}, true},
		"other address":    {binding, &BindingManagementEntryDataType{ClientAddress: address(2)}, false},
		"field is a slice": {usecase, &UseCaseInformationDataType{UseCaseSupport: []UseCaseSupportType{{}}}, false},
	} {
		t.Run(name, func(t *testing.T) {
			assert.NotPanics(t, func() { assert.Equal(t, tc.want, tc.filter.SelectorMatch(tc.item)) })
		})
	}
}
