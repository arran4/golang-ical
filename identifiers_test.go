package ics

import (
	"errors"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestASCIIIdentifierHelpersAndLookalikes(t *testing.T) {
	assert.Equal(t, "SUMMARY", upperASCIIToken("Summary"))
	assert.Equal(t, "REFRESH-INTERVAL", upperASCIIToken("refresh-interval"))
	// Non-ASCII bytes and invalid UTF-8 sequences must remain untouched.
	invalidUTF8 := "x-\xff\xfe-abc"
	assert.Equal(t, "X-\xff\xfe-ABC", upperASCIIToken(invalidUTF8))

	// Unicode lookalikes must never match ASCII identifiers.
	for _, tc := range []struct {
		candidate string
		target    string
	}{
		{"\u0131", "I"},             // Latin small letter dotless i
		{"\u017fummary", "SUMMARY"}, // Latin small letter long s
		{"\u212a", "K"},             // Kelvin sign
		{"ur\u0131", "URI"},
		{"da\u0131ly", "DAILY"},
		{"\u017fu", "SU"},
	} {
		assert.False(t, equalASCIIToken(tc.candidate, tc.target), "lookalike %q matched %q", tc.candidate, tc.target)
		assert.False(t, ValueDataType(tc.target).Matches(tc.candidate))
	}

	assert.True(t, ComponentPropertySummary.Matches("summary"))
	assert.True(t, Property("REFRESH-INTERVAL").Matches("ReFrEsH-iNtErVaL"))
	assert.True(t, ParameterValue.Matches("value"))
	assert.True(t, ComponentVEvent.Matches("vevent"))
	assert.True(t, ValueDataTypeDateTime.Matches("date-time"))
	assert.True(t, FrequencyWeekly.Matches("weekly"))
	assert.True(t, WeekdayMonday.Matches("mo"))
	assert.True(t, hasASCIITokenPrefix("x-custom-prop", "X-"))
	assert.False(t, hasASCIITokenPrefix("custom", "X-"))
}

func TestValueTypeAmbiguityAndDeterminism(t *testing.T) {
	t.Run("canonical uppercase preferred over lowercase conflict", func(t *testing.T) {
		p := BaseProperty{
			IANAToken: "X-CUSTOM",
			ICalParameters: map[string][]string{
				"VALUE": {"uri"},
				"value": {"TEXT"},
			},
			Value: "https://example.com/a,b",
		}
		for i := 0; i < 20; i++ {
			assert.Equal(t, ValueDataTypeUri, p.GetValueType())
			dt, err := p.ResolveValueType()
			require.NoError(t, err)
			assert.Equal(t, ValueDataTypeUri, dt)
		}
		var out strings.Builder
		require.NoError(t, p.SerializeTo(&out, defaultSerializationOptions()))
		assert.Contains(t, out.String(), ":https://example.com/a,b")
	})

	t.Run("conflicting non-canonical aliases stay opaque rather than guessing TEXT", func(t *testing.T) {
		p := BaseProperty{
			IANAToken: "SUMMARY",
			ICalParameters: map[string][]string{
				"Value": {"URI"},
				"value": {"TEXT"},
			},
			Value: `Board\, prep`,
		}
		for i := 0; i < 20; i++ {
			assert.Equal(t, ValueDataType(""), p.GetValueType())
		}
		dt, err := p.ResolveValueType(AmbiguityPreserveOpaque)
		require.NoError(t, err)
		assert.Equal(t, ValueDataType(""), dt)

		_, err = p.ResolveValueType(AmbiguityReject)
		require.Error(t, err)
		assert.True(t, errors.Is(err, ErrAmbiguousParameter))

		// Serialization must not apply TEXT escaping to opaque/conflicting VALUE.
		var out strings.Builder
		require.NoError(t, p.SerializeTo(&out, defaultSerializationOptions()))
		assert.Contains(t, out.String(), `:Board\, prep`)
	})

	t.Run("equivalent aliases resolve canonically", func(t *testing.T) {
		p := BaseProperty{
			IANAToken: "X-CUSTOM",
			ICalParameters: map[string][]string{
				"Value": {"text"},
				"value": {"TEXT"},
			},
		}
		assert.Equal(t, ValueDataTypeText, p.GetValueType())
		dt, err := p.ResolveValueType(AmbiguityPreserveOpaque)
		require.NoError(t, err)
		assert.Equal(t, ValueDataTypeText, dt)

		_, err = p.ResolveValueType(AmbiguityReject)
		require.Error(t, err)
		assert.True(t, errors.Is(err, ErrAmbiguousParameter))
	})

	t.Run("empty or multi-valued VALUE is opaque not TEXT", func(t *testing.T) {
		for _, vals := range [][]string{{""}, {"DATE", "TEXT"}} {
			p := BaseProperty{
				IANAToken:      "SUMMARY",
				ICalParameters: map[string][]string{"VALUE": vals},
			}
			assert.Equal(t, ValueDataType(""), p.GetValueType())
			_, err := p.ResolveValueType(AmbiguityReject)
			require.Error(t, err)
			assert.True(t, errors.Is(err, ErrInvalidValueType))
		}
	})

	t.Run("custom parameter resolver", func(t *testing.T) {
		p := BaseProperty{
			IANAToken: "X-CUSTOM",
			ICalParameters: map[string][]string{
				"Value": {"URI"},
				"value": {"TEXT"},
			},
		}
		dt, err := p.ResolveValueType(ParameterResolver(func(param Parameter, candidates map[string][]string) (string, []string, error) {
			assert.Equal(t, ParameterValue, param)
			return "value", candidates["value"], nil
		}))
		require.NoError(t, err)
		assert.Equal(t, ValueDataTypeText, dt)
	})

	t.Run("parse and serialize consistency on conflicting VALUE", func(t *testing.T) {
		prop, err := ParseProperty(ContentLine(`X-CUSTOM;VALUE=URI;value=TEXT:https://example.com/a,b`))
		require.NoError(t, err)
		assert.Equal(t, ValueDataTypeUri, prop.GetValueType())
		assert.Equal(t, "https://example.com/a,b", prop.Value)

		var out strings.Builder
		require.NoError(t, prop.SerializeTo(&out, defaultSerializationOptions()))
		assert.Contains(t, out.String(), ":https://example.com/a,b")
	})
}

func TestPropertyOperationsCaseAndPreservation(t *testing.T) {
	t.Run("GetProperty prefers exact then ASCII match", func(t *testing.T) {
		e := NewEvent("id")
		e.Properties = append(e.Properties,
			IANAProperty{BaseProperty{IANAToken: "summary", Value: "lower"}},
			IANAProperty{BaseProperty{IANAToken: "SUMMARY", Value: "exact"}},
		)
		got := e.GetProperty(ComponentPropertySummary)
		require.NotNil(t, got)
		assert.Equal(t, "exact", got.Value)

		all := e.GetProperties(ComponentPropertySummary)
		require.Len(t, all, 2)
		assert.True(t, e.HasProperty(ComponentPropertySummary))

		exactOnly := e.GetPropertiesWithOptions(ComponentPropertySummary, IdentifierMatcher(ExactIdentifierMatch))
		require.Len(t, exactOnly, 1)
		assert.Equal(t, "exact", exactOnly[0].Value)
	})

	t.Run("SetProperty preserves existing spelling and does not delete differently cased siblings", func(t *testing.T) {
		e := NewEvent("id")
		e.Properties = append(e.Properties,
			IANAProperty{BaseProperty{IANAToken: "summary", Value: "first", ICalParameters: map[string][]string{"LANGUAGE": {"en"}}}},
			IANAProperty{BaseProperty{IANAToken: "Summary", Value: "second", ICalParameters: map[string][]string{"LANGUAGE": {"fr"}}}},
		)
		e.SetProperty(ComponentPropertySummary, "updated")
		all := e.GetProperties(ComponentPropertySummary)
		require.Len(t, all, 2)
		assert.Equal(t, "summary", all[0].IANAToken)
		assert.Equal(t, "updated", all[0].Value)
		assert.Empty(t, all[0].ICalParameters)
		assert.Equal(t, "Summary", all[1].IANAToken)
		assert.Equal(t, "second", all[1].Value)
	})

	t.Run("SetPropertyWithOptions preserves parameters", func(t *testing.T) {
		e := NewEvent("id")
		e.AddProperty("summary", "old", &KeyValues{Key: "language", Value: []string{"en-AU"}}, WithCN("Team"))
		require.NoError(t, e.SetPropertyWithOptions(ComponentPropertySummary, "new", WithPreserveParameters()))
		p := e.GetProperty(ComponentPropertySummary)
		require.NotNil(t, p)
		assert.Equal(t, "new", p.Value)
		assert.Equal(t, []string{"en-AU"}, p.ICalParameters["language"])
		assert.Equal(t, []string{"Team"}, p.ICalParameters["CN"])

		// Override one preserved parameter using ASCII key match while keeping others.
		require.NoError(t, e.SetPropertyWithOptions(
			ComponentPropertySummary,
			"newer",
			WithPreserveParameters(),
			&KeyValues{Key: "LANGUAGE", Value: []string{"fr"}},
		))
		p = e.GetProperty(ComponentPropertySummary)
		assert.Equal(t, "newer", p.Value)
		assert.Equal(t, []string{"fr"}, p.ICalParameters["language"])
		assert.Equal(t, []string{"Team"}, p.ICalParameters["CN"])
	})

	t.Run("RemovePropertyWithOptions exact vs semantic", func(t *testing.T) {
		e := NewEvent("id")
		e.AddProperty("summary", "lower")
		e.AddProperty("SUMMARY", "upper")
		removed, err := e.RemovePropertyWithOptions(ComponentPropertySummary, IdentifierMatcher(ExactIdentifierMatch))
		require.NoError(t, err)
		require.Len(t, removed, 1)
		assert.Equal(t, "upper", removed[0].Value)
		require.Len(t, e.GetProperties(ComponentPropertySummary), 1)
		assert.Equal(t, "lower", e.GetProperty(ComponentPropertySummary).Value)
	})

	t.Run("Calendar property matching and preservation", func(t *testing.T) {
		cal := NewCalendar()
		cal.CalendarProperties = append(cal.CalendarProperties,
			CalendarProperty{BaseProperty{IANAToken: "name", Value: "Old", ICalParameters: map[string][]string{"LANGUAGE": {"en"}}}},
		)
		require.True(t, cal.HasProperty(PropertyName))
		require.NoError(t, cal.SetPropertyWithOptions(PropertyName, "New", WithPreserveParameters()))
		got := cal.GetProperty(PropertyName)
		require.NotNil(t, got)
		assert.Equal(t, "name", got.IANAToken)
		assert.Equal(t, "New", got.Value)
		assert.Equal(t, []string{"en"}, got.ICalParameters["LANGUAGE"])
	})
}
