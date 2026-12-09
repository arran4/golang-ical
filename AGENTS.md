# Repository Guidelines (`AGENTS.md`)

This repository (`github.com/arran4/golang-ical`) is a text-oriented iCalendar (RFC 5545 / RFC 6868 / RFC 7986 / RFC 9074) parser and serializer for Go. Changes must respect the project's established design philosophy and compatibility guarantees.

## 1. Compatibility & API Evolution

- **Backward compatibility first**: Existing public function signatures, struct fields, default parsing behaviors, and default serialization outputs must remain source-, interface-, and behavior-compatible unless an explicit V2 breaking change is planned.
- **Additive options over breaking changes**: Introduce new behaviors through `*WithOptions` methods, functional options (`ParseOption`, `SerializationOption`, `CalendarOption`), or type-switched variadic `ops ...any` arguments rather than changing existing non-variadic signatures.
- **Preserve historical defaults**:
  - Floating `DATE-TIME` and civil `DATE` values default to `time.Local` unless `WithFallbackLocation(...)`, `*time.Location`, or `SetFallbackLocation(...)` is configured.
  - Legacy setters (`SetStartAt`, `SetEndAt`, `SetDueAt`) write UTC (`Z`) by default; use `Set*InLocation` or `Set*Floating` for TZID or floating output.
  - `ToText` and default `Serialize` preserve raw bytes (including control characters and CR/CRLF) for existing consumers; use `ToTextWithOptions`, `WithInvalidCharHandler`, `WithNormalizeLineBreaks`, or `WithStandardsSerialization` for strict RFC sanitization.
  - Legacy parameter quoting/escaping remains default; enable RFC 6868 via `WithRFC6868Parameters(true)` or `WithStandardsSerialization()`.

## 2. Representation Principles

- **Text-oriented model**: Strings, slices, and maps (`BaseProperty`, `IANAProperty`, `ICalParameters map[string][]string`) are the authoritative representation. Do not replace properties with mandatory typed object models.
- **On-demand interpretation without mutation**: Interpreting properties (e.g., `GetTemporalProperty`, `GetRRules`, `GetDuration`, `GetRDateValues`, `Interval`, `IsDuring`, `ResolveValueType`) must not unexpectedly mutate stored property text or parameters.
- **Preserve unknown/non-standard content**: Unknown properties, parameters, and components should round-trip verbatim unless strict handlers (`StrictUnknownCalendarPropertyHandler`, `StrictUnknownComponentPropertyHandler`, `StrictUnknownComponentHandler`) are explicitly chosen.

## 3. Implementation Conventions

- Keep changes small, idiomatic, and local. Maintain Go 1.20 compatibility (`go.mod` `go 1.20`).
- Prefer fixed ASCII switches (`switch ...`) and byte-oriented ASCII case helpers (`upperASCIIToken`, `equalASCIIToken`) over mutable maps or locale-sensitive conversions for fixed grammatical tokens.
- Prefer exported fields on small value types (`Duration`, `EventInterval`, `CivilDate`, `FloatingDateTime`, `UTCDateTime`, `ZonedDateTime`, `ExplicitPeriod`, `DurationPeriod`) and small capability interfaces/callbacks (`TemporalValue`, `RecurrenceDateValue`, `PeriodValue`, `InvalidCharHandler`, `ParameterValueCodec`, `RecurrenceEvaluator`) over deep inheritance hierarchies.
- Keep TEXT-list (`CATEGORIES`, `RESOURCES`) escaping distinct so comma-separated values round-trip cleanly (`#165`).

## 4. Review, Compatibility & Testing Discipline

- **Check downstream usage & related PRs**: Before altering public types, error behavior, defaults, or parsing/serialization conventions, inspect known downstream consumers and related open/merged PRs/issues for real-world expectations.
- **Identify irreversible transformations**: Explicitly distinguish lossless round-trip paths from lossy normalization (such as line unfolding, parameter sorting, control stripping/replacement, or TZID mapping) and guard strict sanitization behind explicit options or `SerializeTo` error paths.
- **Verify parsing and serialization together**: Changes to escaping, parameter codecs, `VALUE`/`TZID` resolution, or `RRULE`/`RDATE`/`EXDATE` formatting must be tested as parse+serialize round trips in addition to unit checks.
- **Regression tests from contributor requirements**: Derive regression tests directly from reported issue/PR requirements, edge cases, and real-world calendar fixtures, not only the proposed implementation details.
- **Disclose changes and limitations**: Document any unavoidable compatibility differences, behavioral nuances, or remaining limitations in release notes, docs, or PR summaries.

## 5. Verification Before Pushing

Run these checks locally before submitting changes:

```sh
gofmt -l .
go test -race -count=1 ./...
go vet ./...
go build ./examples/... ./cmd/...
```

## Test organization

- Place tests in the `_test.go` file corresponding to the implementation under test. Avoid one-off review, issue or feature-specific test files when the existing file is suitable.
- Separate fuzz, benchmark or external-package tests when that boundary is useful. Use `testdata/` and embedded fixtures for reusable or substantial calendar inputs; preserve meaningful malformed input and exact line endings where relevant.
- Keep release history and implementation reports in PR descriptions or release notes, not the README. User documentation should explain usage and limitations.
