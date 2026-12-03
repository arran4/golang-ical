package ics

import (
	"fmt"
	"sort"
)

// upperASCIIToken converts ASCII lowercase letters ('a'-'z') to uppercase
// ('A'-'Z') at the byte level. Non-ASCII bytes, Unicode lookalikes, and
// invalid UTF-8 sequences are preserved untouched without allocation when no
// ASCII lowercase byte is present.
func upperASCIIToken(s string) string {
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c >= 'a' && c <= 'z' {
			buf := make([]byte, len(s))
			copy(buf, s[:i])
			buf[i] = c - ('a' - 'A')
			for j := i + 1; j < len(s); j++ {
				b := s[j]
				if b >= 'a' && b <= 'z' {
					b -= 'a' - 'A'
				}
				buf[j] = b
			}
			return string(buf)
		}
	}
	return s
}

// equalASCIIToken compares two iCalendar grammatical identifiers using ASCII
// case-insensitive byte matching (RFC 5545 §3.1, §3.5). Non-ASCII lookalikes
// never match ASCII identifiers.
func equalASCIIToken(a, b string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := 0; i < len(a); i++ {
		ca := a[i]
		cb := b[i]
		if ca == cb {
			continue
		}
		if ca >= 'a' && ca <= 'z' {
			ca -= 'a' - 'A'
		}
		if cb >= 'a' && cb <= 'z' {
			cb -= 'a' - 'A'
		}
		if ca != cb {
			return false
		}
	}
	return true
}

// hasASCIITokenPrefix reports whether s begins with prefix using ASCII
// case-insensitive byte matching.
func hasASCIITokenPrefix(s, prefix string) bool {
	if len(s) < len(prefix) {
		return false
	}
	return equalASCIIToken(s[:len(prefix)], prefix)
}

// Matches reports whether token matches p using ASCII case-insensitive comparison.
func (p Property) Matches(token string) bool {
	return equalASCIIToken(string(p), token)
}

// Matches reports whether token matches cp using ASCII case-insensitive comparison.
func (cp ComponentProperty) Matches(token string) bool {
	return equalASCIIToken(string(cp), token)
}

// Matches reports whether name matches p using ASCII case-insensitive comparison.
func (p Parameter) Matches(name string) bool {
	return equalASCIIToken(string(p), name)
}

// Matches reports whether name matches ct using ASCII case-insensitive comparison.
func (ct ComponentType) Matches(name string) bool {
	return equalASCIIToken(string(ct), name)
}

// Matches reports whether value matches v using ASCII case-insensitive comparison.
func (v ValueDataType) Matches(value string) bool {
	return equalASCIIToken(string(v), value)
}

// Matches reports whether value matches f using ASCII case-insensitive comparison.
func (f Frequency) Matches(value string) bool {
	return equalASCIIToken(string(f), value)
}

// Matches reports whether value matches w using ASCII case-insensitive comparison.
func (w Weekday) Matches(value string) bool {
	return equalASCIIToken(string(w), value)
}

// IdentifierMatcher determines whether a stored candidate identifier matches a
// target identifier.
type IdentifierMatcher func(candidate, target string) bool

// IdentifierMatchers is an ordered list of IdentifierMatcher stages.
// Matching evaluates each stage across all candidates before falling back to
// later stages.
type IdentifierMatchers []IdentifierMatcher

// OrderedIdentifierMatchers constructs an ordered multi-stage matcher sequence.
func OrderedIdentifierMatchers(matchers ...IdentifierMatcher) IdentifierMatchers {
	out := make(IdentifierMatchers, 0, len(matchers))
	for _, m := range matchers {
		if m != nil {
			out = append(out, m)
		}
	}
	return out
}

var (
	defaultFirstMatchStages = IdentifierMatchers{ExactIdentifierMatch, ASCIIIdentifierMatch}
	defaultAllMatchStages   = IdentifierMatchers{ASCIIIdentifierMatch}
)

func findFirstMatchingIndex[T any](items []T, token func(T) string, target string, stages IdentifierMatchers) int {
	for _, m := range stages {
		if m == nil {
			continue
		}
		for i := range items {
			if m(token(items[i]), target) {
				return i
			}
		}
	}
	return -1
}

func findAllMatchingIndices[T any](items []T, token func(T) string, target string, stages IdentifierMatchers) []int {
	for _, m := range stages {
		if m == nil {
			continue
		}
		var indices []int
		for i := range items {
			if m(token(items[i]), target) {
				indices = append(indices, i)
			}
		}
		if len(indices) > 0 {
			return indices
		}
	}
	return nil
}

// ExactIdentifierMatch compares identifiers byte-for-byte with exact casing.
func ExactIdentifierMatch(candidate, target string) bool {
	return candidate == target
}

// ASCIIIdentifierMatch compares identifiers using ASCII case-insensitive matching.
func ASCIIIdentifierMatch(candidate, target string) bool {
	return equalASCIIToken(candidate, target)
}

// AmbiguityPolicy controls how conflicting or duplicate differently-cased
// parameter declarations are resolved during semantic lookup.
type AmbiguityPolicy int

const (
	// AmbiguityPreferCanonical selects the canonical uppercase parameter key
	// when present, resolves equivalent declarations to their common value, and
	// treats unresolved conflicting declarations as opaque ("") rather than
	// depending on map iteration order or guessing TEXT.
	AmbiguityPreferCanonical AmbiguityPolicy = iota
	// AmbiguityPreserveOpaque treats any conflicting parameter declarations as
	// opaque ("") even if a canonical uppercase key is present, while still
	// resolving equivalent declarations.
	AmbiguityPreserveOpaque
	// AmbiguityReject returns ErrAmbiguousParameter whenever multiple
	// differently-cased keys exist for the same parameter, or ErrInvalidValueType
	// when an explicit VALUE declaration is empty or multi-valued.
	AmbiguityReject
)

// ParameterResolver resolves multiple candidate parameter keys into a single
// canonical key and value slice, or returns an error.
type ParameterResolver func(param Parameter, candidates map[string][]string) (string, []string, error)

// PreserveParametersOption instructs SetPropertyWithOptions to preserve
// existing parameters on a matched property unless overridden by explicitly
// supplied PropertyParameter arguments.
type PreserveParametersOption bool

// WithPreserveParameters returns an option that retains existing parameters on
// a matched property when updating its value.
func WithPreserveParameters() PreserveParametersOption {
	return PreserveParametersOption(true)
}

// MergeParametersOption instructs SetPropertyWithOptions to append supplied
// parameter values onto matching existing parameter keys while keeping other
// existing parameters intact.
type MergeParametersOption bool

// WithMergeParameters returns an option that merges supplied parameter values
// into existing parameters on a matched property.
func WithMergeParameters() MergeParametersOption {
	return MergeParametersOption(true)
}

// findParameterKeys returns all keys in params matching param via ASCII
// case-insensitive comparison in a deterministic order: the canonical exact key
// (if present) comes first, followed by remaining matches sorted lexicographically.
func findParameterKeys(params map[string][]string, param Parameter) []string {
	if len(params) == 0 {
		return nil
	}
	target := string(param)
	var exactFound bool
	var others []string
	for k := range params {
		if k == target {
			exactFound = true
			continue
		}
		if equalASCIIToken(k, target) {
			others = append(others, k)
		}
	}
	if !exactFound && len(others) == 0 {
		return nil
	}
	sort.Strings(others)
	if exactFound {
		keys := make([]string, 0, 1+len(others))
		keys = append(keys, target)
		keys = append(keys, others...)
		return keys
	}
	return others
}

// lookupParameterValues resolves parameter values deterministically across
// case-insensitive map keys.
func lookupParameterValues(params map[string][]string, param Parameter, policy AmbiguityPolicy, resolver ParameterResolver) ([]string, bool, error) {
	keys := findParameterKeys(params, param)
	if len(keys) == 0 {
		return nil, false, nil
	}
	if resolver != nil {
		candidates := make(map[string][]string, len(keys))
		for _, k := range keys {
			candidates[k] = params[k]
		}
		_, resolved, err := resolver(param, candidates)
		if err != nil {
			return nil, true, err
		}
		return resolved, true, nil
	}
	if len(keys) == 1 {
		return params[keys[0]], true, nil
	}
	switch policy {
	case AmbiguityReject:
		return nil, true, fmt.Errorf("%w: multiple declarations for %s (%v)", ErrAmbiguousParameter, param, keys)
	case AmbiguityPreferCanonical:
		if keys[0] == string(param) {
			return params[keys[0]], true, nil
		}
	}
	// Check if all candidate declarations have identical values.
	first := params[keys[0]]
	allEqual := true
	for _, k := range keys[1:] {
		if !stringSlicesEqual(first, params[k]) {
			allEqual = false
			break
		}
	}
	if allEqual {
		return first, true, nil
	}
	return nil, true, fmt.Errorf("%w: conflicting declarations for %s (%v)", ErrAmbiguousParameter, param, keys)
}

func stringSlicesEqual(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// canonicalValueDataType maps standard RFC 5545 value data type names
// ASCII-case-insensitively to their canonical uppercase ValueDataType constant.
// Unknown extension types keep their original spelling verbatim.
func canonicalValueDataType(raw string) ValueDataType {
	switch ValueDataType(upperASCIIToken(raw)) {
	case ValueDataTypeBinary:
		return ValueDataTypeBinary
	case ValueDataTypeBoolean:
		return ValueDataTypeBoolean
	case ValueDataTypeCalAddress:
		return ValueDataTypeCalAddress
	case ValueDataTypeDate:
		return ValueDataTypeDate
	case ValueDataTypeDateTime:
		return ValueDataTypeDateTime
	case ValueDataTypeDuration:
		return ValueDataTypeDuration
	case ValueDataTypeFloat:
		return ValueDataTypeFloat
	case ValueDataTypeInteger:
		return ValueDataTypeInteger
	case ValueDataTypePeriod:
		return ValueDataTypePeriod
	case ValueDataTypeRecur:
		return ValueDataTypeRecur
	case ValueDataTypeText:
		return ValueDataTypeText
	case ValueDataTypeTime:
		return ValueDataTypeTime
	case ValueDataTypeUri:
		return ValueDataTypeUri
	case ValueDataTypeUtcOffset:
		return ValueDataTypeUtcOffset
	default:
		return ValueDataType(raw)
	}
}

func defaultValueTypeForProperty(propToken string) ValueDataType {
	// Defaults from RFC 5545 §3.8 and RFC 7986 §5 if VALUE is unspecified.
	switch Property(upperASCIIToken(propToken)) {
	default:
		fallthrough
	case PropertyCalscale, PropertyMethod, PropertyProductId, PropertyVersion, PropertyCategories, PropertyClass,
		PropertyComment, PropertyDescription, PropertyLocation, PropertyResources, PropertyStatus, PropertySummary,
		PropertyTransp, PropertyTzid, PropertyTzname, PropertyContact, PropertyRelatedTo, PropertyUid, PropertyAction,
		PropertyRequestStatus, PropertyName, PropertyColor:
		return ValueDataTypeText

	case PropertyAttach, PropertyTzurl, PropertyUrl, PropertySource:
		return ValueDataTypeUri

	case PropertyGeo:
		return ValueDataTypeFloat

	case PropertyPercentComplete, PropertyPriority, PropertyRepeat, PropertySequence:
		return ValueDataTypeInteger

	case PropertyCompleted, PropertyDtend, PropertyDue, PropertyDtstart, PropertyRecurrenceId, PropertyExdate,
		PropertyRdate, PropertyCreated, PropertyDtstamp, PropertyLastModified:
		return ValueDataTypeDateTime

	case PropertyDuration, PropertyTrigger:
		return ValueDataTypeDuration

	case PropertyFreebusy:
		return ValueDataTypePeriod

	case PropertyTzoffsetfrom, PropertyTzoffsetto:
		return ValueDataTypeUtcOffset

	case PropertyAttendee, PropertyOrganizer:
		return ValueDataTypeCalAddress

	case PropertyRrule, PropertyExrule:
		return ValueDataTypeRecur
	}
}

func resolveValueType(params map[string][]string, propToken string, policy AmbiguityPolicy, resolver ParameterResolver) (ValueDataType, error) {
	keys := findParameterKeys(params, ParameterValue)
	if len(keys) == 0 {
		return defaultValueTypeForProperty(propToken), nil
	}

	if resolver != nil {
		candidates := make(map[string][]string, len(keys))
		for _, k := range keys {
			candidates[k] = params[k]
		}
		_, resolved, err := resolver(ParameterValue, candidates)
		if err != nil {
			return "", err
		}
		if len(resolved) != 1 || resolved[0] == "" {
			if policy == AmbiguityReject {
				return "", fmt.Errorf("%w: empty or multi-valued VALUE parameter", ErrInvalidValueType)
			}
			return "", nil
		}
		return canonicalValueDataType(resolved[0]), nil
	}

	if len(keys) == 1 {
		vals := params[keys[0]]
		if len(vals) != 1 || vals[0] == "" {
			if policy == AmbiguityReject {
				return "", fmt.Errorf("%w: empty or multi-valued VALUE parameter", ErrInvalidValueType)
			}
			return "", nil
		}
		return canonicalValueDataType(vals[0]), nil
	}

	// Multiple differently-cased VALUE declarations exist.
	if policy == AmbiguityReject {
		return "", fmt.Errorf("%w: multiple VALUE declarations (%v)", ErrAmbiguousParameter, keys)
	}

	if policy == AmbiguityPreferCanonical && keys[0] == string(ParameterValue) {
		vals := params[keys[0]]
		if len(vals) != 1 || vals[0] == "" {
			return "", nil
		}
		return canonicalValueDataType(vals[0]), nil
	}

	// Check whether all declarations agree semantically.
	var common ValueDataType
	for i, k := range keys {
		vals := params[k]
		if len(vals) != 1 || vals[0] == "" {
			return "", nil
		}
		dt := canonicalValueDataType(vals[0])
		if i == 0 {
			common = dt
			continue
		}
		if dt != common {
			// Conflicting declarations with no canonical resolution remain opaque
			// rather than guessing TEXT or relying on map iteration order.
			return "", nil
		}
	}
	return common, nil
}

// ResolveValueType interprets the property's VALUE parameter (or property-name
// default when absent) using optional AmbiguityPolicy and ParameterResolver
// arguments.
//
// Under the default AmbiguityPreferCanonical policy, an exact canonical "VALUE"
// key takes precedence over case-folded aliases, equivalent declarations
// resolve to their canonical ValueDataType, and unresolved conflicting or
// malformed VALUE declarations return "" with a nil error instead of guessing
// ValueDataTypeText. Pass AmbiguityReject to receive an error on ambiguity or
// malformed declarations.
func (bp *BaseProperty) ResolveValueType(ops ...any) (ValueDataType, error) {
	if bp == nil {
		return "", nil
	}
	policy := AmbiguityPreferCanonical
	var resolver ParameterResolver
	for i, op := range ops {
		switch v := op.(type) {
		case nil:
			continue
		case AmbiguityPolicy:
			policy = v
		case ParameterResolver:
			resolver = v
		case func(Parameter, map[string][]string) (string, []string, error):
			resolver = ParameterResolver(v)
		default:
			return "", fmt.Errorf("%w %d: %T", ErrInvalidOpArg, i, op)
		}
	}
	return resolveValueType(bp.ICalParameters, bp.IANAToken, policy, resolver)
}

func applyPropertyParameters(existing map[string][]string, params []PropertyParameter, preserve bool, merge bool) map[string][]string {
	var target map[string][]string
	if (preserve || merge) && existing != nil {
		target = make(map[string][]string, len(existing)+len(params))
		for k, vs := range existing {
			cp := make([]string, len(vs))
			copy(cp, vs)
			target[k] = cp
		}
	} else {
		target = make(map[string][]string, len(params))
	}

	for _, p := range params {
		if p == nil {
			continue
		}
		k, v := p.KeyValue()
		cp := make([]string, len(v))
		copy(cp, v)
		if preserve || merge {
			keys := findParameterKeys(target, Parameter(k))
			if len(keys) > 0 {
				if merge {
					target[keys[0]] = append(target[keys[0]], cp...)
				} else {
					target[keys[0]] = cp
				}
				continue
			}
		}
		target[k] = cp
	}
	return target
}
