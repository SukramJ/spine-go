package model

import (
	"testing"

	"github.com/enbility/spine-go/util"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type (
	semps    = SmartEnergyManagementPsDataType
	sempsAlt = SmartEnergyManagementPsAlternativesType
	sempsSeq = SmartEnergyManagementPsPowerSequenceType
	sempsSlt = SmartEnergyManagementPsPowerTimeSlotType
)

func sempsAlternative(id int, seqs ...sempsSeq) sempsAlt {
	alt := sempsAlt{PowerSequence: seqs}
	if id >= 0 {
		alt.Relation = &SmartEnergyManagementPsAlternativesRelationType{AlternativesId: util.Ptr(AlternativesIdType(id))}
	}
	return alt
}

func sempsSequence(id int, slots ...sempsSlt) sempsSeq {
	seq := sempsSeq{PowerTimeSlot: slots}
	if id >= 0 {
		seq.Description = &PowerSequenceDescriptionDataType{SequenceId: util.Ptr(PowerSequenceIdType(id))}
	}
	return seq
}

func sempsSlot(number int, types ...PowerTimeSlotValueTypeType) sempsSlt {
	slot := sempsSlt{}
	if number >= 0 {
		slot.Schedule = &PowerTimeSlotScheduleDataType{SlotNumber: util.Ptr(PowerTimeSlotNumberType(number))}
	}
	if len(types) > 0 {
		slot.ValueList = &SmartEnergyManagementPsPowerTimeSlotValueListType{}
	}
	for _, vt := range types {
		slot.ValueList.Value = append(slot.ValueList.Value, PowerTimeSlotValueDataType{ValueType: util.Ptr(vt), Value: NewScaledNumberType(7)})
	}
	return slot
}

// sempsCount is the number of sequences, slots and values.
func sempsCount(d *semps) [3]int {
	var n [3]int
	for _, alt := range d.Alternatives {
		n[0] += len(alt.PowerSequence)
		for _, seq := range alt.PowerSequence {
			n[1] += len(seq.PowerTimeSlot)
			for _, slot := range seq.PowerTimeSlot {
				if slot.ValueList != nil {
					n[2] += len(slot.ValueList.Value)
				}
			}
		}
	}
	return n
}

// An update without a key applies to all entries of that level. It changes what they
// have, an unknown entry below them is added only if one entry is meant: named by its
// key, or the only one.
func TestSmartEnergyManagementPs_UpdateList_AddsBelowOneEntryOnly(t *testing.T) {
	const power, powerMax = PowerTimeSlotValueTypeTypePower, PowerTimeSlotValueTypeTypePowerMax
	many := func() *semps {
		var alts []sempsAlt
		for a := range 2 {
			var seqs []sempsSeq
			for s := range 3 {
				seqs = append(seqs, sempsSequence(s, sempsSlot(1, power), sempsSlot(2, power)))
			}
			alts = append(alts, sempsAlternative(a, seqs...))
		}
		return &semps{Alternatives: alts}
	}
	one := func() *semps {
		return &semps{Alternatives: []sempsAlt{sempsAlternative(0, sempsSequence(0, sempsSlot(1, power)))}}
	}
	partial := func(sel *SmartEnergyManagementPsDataSelectorsType) *FilterType {
		f := NewFilterTypePartial()
		f.SmartEnergyManagementPsDataSelectors = sel
		return f
	}

	for name, tc := range map[string]struct {
		stored *semps
		update sempsAlt
		sel    *SmartEnergyManagementPsDataSelectorsType
		want   [3]int
	}{
		"sequence, all alternatives": {many(), sempsAlternative(-1, sempsSequence(9)), nil, [3]int{6, 12, 12}},
		"slot, all sequences":        {many(), sempsAlternative(0, sempsSequence(-1, sempsSlot(7))), nil, [3]int{6, 12, 12}},
		"slot, same sequence of all": {many(), sempsAlternative(-1, sempsSequence(1, sempsSlot(7))), nil, [3]int{6, 12, 12}},
		"value, all slots":           {many(), sempsAlternative(0, sempsSequence(0, sempsSlot(-1, powerMax))), nil, [3]int{6, 12, 12}},
		"value, all of everything":   {many(), sempsAlternative(-1, sempsSequence(-1, sempsSlot(-1, powerMax))), nil, [3]int{6, 12, 12}},
		"value, selected slots": {many(), sempsAlternative(-1, sempsSequence(-1, sempsSlot(-1, powerMax))),
			&SmartEnergyManagementPsDataSelectorsType{PowerTimeSlotSchedule: &PowerTimeSlotScheduleListDataSelectorsType{
				SlotNumber: util.Ptr(PowerTimeSlotNumberType(1))}}, [3]int{6, 12, 12}},

		"all keys given": {many(), sempsAlternative(1, sempsSequence(2, sempsSlot(7, power))), nil, [3]int{6, 13, 13}},
		"value, one selected slot": {many(), sempsAlternative(-1, sempsSequence(-1, sempsSlot(-1, powerMax))),
			&SmartEnergyManagementPsDataSelectorsType{
				AlternativesRelation: &PowerSequenceAlternativesRelationListDataSelectorsType{AlternativesId: util.Ptr(AlternativesIdType(0))},
				PowerTimeSlotSchedule: &PowerTimeSlotScheduleListDataSelectorsType{
					SequenceId: util.Ptr(PowerSequenceIdType(0)), SlotNumber: util.Ptr(PowerTimeSlotNumberType(1))}}, [3]int{6, 12, 13}},
		"sequence, the only alternative": {one(), sempsAlternative(-1, sempsSequence(9)), nil, [3]int{2, 1, 1}},
		"slot, the only sequence":        {one(), sempsAlternative(-1, sempsSequence(-1, sempsSlot(7))), nil, [3]int{1, 2, 1}},
		"value, the only slot":           {one(), sempsAlternative(-1, sempsSequence(-1, sempsSlot(-1, powerMax))), nil, [3]int{1, 1, 2}},
	} {
		t.Run(name, func(t *testing.T) {
			for range 2 { // what was added is known the second time
				_, ok := tc.stored.UpdateList(false, true, &semps{Alternatives: []sempsAlt{tc.update}}, partial(tc.sel), nil,
					util.Ptr(FunctionTypeSmartEnergyManagementPsData))
				require.True(t, ok)
				assert.Equal(t, tc.want, sempsCount(tc.stored))
			}
		})
	}
}

// Known entries below several ones are still updated, next to one that is not added.
func TestSmartEnergyManagementPs_UpdateList_UpdatesAllWithoutKey(t *testing.T) {
	const power = PowerTimeSlotValueTypeTypePower
	stored := &semps{Alternatives: []sempsAlt{sempsAlternative(0,
		sempsSequence(0, sempsSlot(1, power)), sempsSequence(1, sempsSlot(1, power)), sempsSequence(2, sempsSlot(2, power)))}}
	slot := sempsSlot(1, power)
	slot.ValueList.Value[0].Value = NewScaledNumberType(42)
	_, ok := stored.UpdateList(false, true, &semps{Alternatives: []sempsAlt{sempsAlternative(-1, sempsSequence(-1, slot))}},
		NewFilterTypePartial(), nil, nil)
	require.True(t, ok)
	var got []float64
	for _, seq := range stored.Alternatives[0].PowerSequence {
		require.Len(t, seq.PowerTimeSlot, 1)
		got = append(got, seq.PowerTimeSlot[0].ValueList.Value[0].Value.GetValue())
	}
	assert.Equal(t, []float64{42, 42, 7}, got)
}

// A value is known by its type, also in a slot that was given without a number.
func TestSmartEnergyManagementPs_UpdateList_SlotWithoutNumber(t *testing.T) {
	const power = PowerTimeSlotValueTypeTypePower
	stored := &semps{Alternatives: []sempsAlt{sempsAlternative(0, sempsSequence(0, sempsSlot(-1, power)))}}
	for range 3 {
		_, ok := stored.UpdateList(false, true, &semps{Alternatives: []sempsAlt{sempsAlternative(0, sempsSequence(0, sempsSlot(-1, power)))}},
			NewFilterTypePartial(), nil, nil)
		require.True(t, ok)
	}
	assert.Equal(t, [3]int{1, 1, 1}, sempsCount(stored))
}
