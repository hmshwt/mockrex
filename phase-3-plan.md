# Phase 3 Plan: YAML Fixture File & Builder Runtime

## What Has Been Built So Far
- CLI loads interfaces and structs (Phase 1).
- Builders are generated for all detected structs (Phase 2).

## Where to Find Previous Code
- `/test/builders/gen_builders.go` (generated builders)
- `/internal/mockrex/` (generator logic)
- `/examples/mockapp/` (sample app)

## What You Need to Implement
- `internal/testrunner/fixtures.go`: Implements `LoadFixtures` to read `fixtures.yaml` and populate the registry.
- `test/fixtures.yaml`: Example fixture data.
- `mockrex.yaml`: Category-to-builder type map.
- Update builder code to support registry population.

## What to Test
- `LoadFixtures` loads YAML and populates registry.
- `ResolveXxx` returns correct struct or nil for sentinels.
- Error handling for missing/invalid YAML.
- See spec-v5.md, Phase 3 for test scenarios.

---

When done, hand off to Phase 4 engineer.