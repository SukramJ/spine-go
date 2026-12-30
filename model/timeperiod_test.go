package model

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestGetTime_WithOffset(t *testing.T) {
	want := time.Date(2022, 2, 1, 18, 32, 52, 0, time.UTC)
	for _, in := range []string{
		"2022-02-01T18:32:52Z", "2022-02-01T18:32:52+00:00", "2022-02-01T19:32:52+01:00", "2022-02-01T13:02:52-05:30",
	} {
		got, err := NewDateTimeType(in).GetTime()
		require.NoError(t, err, in)
		assert.Equal(t, want, got, in)
		got, err = NewAbsoluteOrRelativeTimeType(in).GetTime()
		require.NoError(t, err, in)
		assert.Equal(t, want, got, in)
	}
	got, err := NewDateTimeType("2022-02-01T19:32:52.5+01:00").GetTime()
	require.NoError(t, err)
	assert.Equal(t, want.Add(500*time.Millisecond), got)

	for _, in := range []string{"2022-02-01T19:32:52+0100", "2022-02-01T19:32:52 01:00", "nonsense"} {
		_, err := NewDateTimeType(in).GetTime()
		assert.Error(t, err, in)
	}

	for in, want := range map[string]time.Time{
		"2022-02-01+02:00": time.Date(2022, 1, 31, 22, 0, 0, 0, time.UTC),
		"2022-02-01+07:00": time.Date(2022, 1, 31, 17, 0, 0, 0, time.UTC),
		"2022-02-01-05:00": time.Date(2022, 2, 1, 5, 0, 0, 0, time.UTC),
	} {
		got, err := NewDateType(in).GetTime()
		require.NoError(t, err, in)
		assert.True(t, want.Equal(got), "%s: %s", in, got)
	}
	for _, in := range []string{"19:32:52+07:00", "14:32:52+02:00", "07:32:52-05:00"} {
		got, err := NewTimeType(in).GetTime()
		require.NoError(t, err, in)
		assert.Equal(t, 12, got.UTC().Hour(), in)
	}
}

// A duration that time.Duration can't hold is an error, not another duration.
func TestGetTimeDuration_Range(t *testing.T) {
	for in, want := range map[string]time.Duration{
		"PT1H": time.Hour, "-PT1H": -time.Hour, "P1DT1.5S": 24*time.Hour + 1500*time.Millisecond, "PT2562047H": 2562047 * time.Hour, "P0D": 0,
	} {
		got, err := NewDurationType(0), error(nil)
		*got = DurationType(in)
		d, err := got.GetTimeDuration()
		require.NoError(t, err, in)
		assert.Equal(t, want, d, in)
	}
	for _, in := range []string{"PT9999999999H", "-PT9999999999H", "P300Y", "P200Y200Y", "P200YT1000000H", "PT99999999999999S", "P9999999999999D"} {
		d := DurationType(in)
		_, err := d.GetTimeDuration()
		assert.Error(t, err, in)
		a := AbsoluteOrRelativeTimeType(in)
		assert.False(t, a.IsRelativeTime(), in)
		_, err = a.GetTime()
		assert.Error(t, err, in)
	}
}

// received is a time period as it comes from a remote device.
func received(t *testing.T, data string) *TimePeriodType {
	t.Helper()
	var p TimePeriodType
	require.NoError(t, json.Unmarshal([]byte(data), &p))
	return &p
}

func TestTimePeriod_StartAndEnd(t *testing.T) {
	at := func(d time.Duration) string { return string(*NewDateTimeTypeFromTime(time.Now().Add(d))) }
	for name, tc := range map[string]struct {
		start, end string
		want       time.Duration // negative: an error
	}{
		"starts now":                    {"PT0S", "PT1H", time.Hour},
		"started before, both relative": {"-PT10M", "PT1H", time.Hour},
		"started before, relative end":  {at(-time.Hour), "PT1H", time.Hour},
		"started before, absolute end":  {at(-time.Hour), at(time.Hour), time.Hour},
		"starts now, absolute end":      {"PT0S", at(time.Hour), time.Hour},
		"already over":                  {at(-2 * time.Hour), at(-time.Hour), 0},
		"starts later":                  {at(time.Hour), at(2 * time.Hour), -1},
		"starts later, both relative":   {"PT30M", "PT1H", -1},
		"start can't be read":           {"nonsense", "PT1H", -1},
		"end can't be read":             {"PT0S", "nonsense", -1},
		"end is out of range":           {"PT0S", "PT9999999999H", -1},
	} {
		t.Run(name, func(t *testing.T) {
			got, err := received(t, `{"startTime":"`+tc.start+`","endTime":"`+tc.end+`"}`).GetDuration()
			if tc.want < 0 {
				assert.Error(t, err)
				return
			}
			require.NoError(t, err)
			assert.InDelta(t, tc.want, got, float64(2*time.Second))
		})
	}

	_, err := received(t, `{"startTime":"PT0S"}`).GetDuration()
	assert.Error(t, err, "no end")
}

// The remaining time runs also when a start time is given, and a relative start
// stays readable as such.
func TestTimePeriod_StartAndEnd_Remaining(t *testing.T) {
	p := received(t, `{"startTime":"PT0S","endTime":"PT1H"}`)
	assert.Equal(t, "PT0S", string(*p.StartTime))
	require.False(t, p.EndTime.IsRelativeTime(), "the end is kept as a point in time")
	*p.EndTime = *NewAbsoluteOrRelativeTimeTypeFromTime(time.Now().Add(10 * time.Minute)) // 50 minutes later
	got, err := p.GetDuration()
	require.NoError(t, err)
	assert.InDelta(t, 10*time.Minute, got, float64(2*time.Second))

	data, err := json.Marshal(p)
	require.NoError(t, err)
	var sent struct{ StartTime, EndTime AbsoluteOrRelativeTimeType }
	require.NoError(t, json.Unmarshal(data, &sent))
	assert.Equal(t, "PT0S", string(sent.StartTime))
	assert.True(t, sent.EndTime.IsRelativeTime(), "sent as it came: %s", data)

	// a period that starts later is sent on unchanged
	const later = `{"startTime":"PT30M","endTime":"PT1H"}`
	data, err = json.Marshal(received(t, later))
	require.NoError(t, err)
	assert.JSONEq(t, later, string(data))
	const absolute = `{"startTime":"2022-02-01T18:00:00Z","endTime":"2022-02-01T19:00:00Z"}`
	data, err = json.Marshal(received(t, absolute))
	require.NoError(t, err)
	assert.JSONEq(t, absolute, string(data))
}
