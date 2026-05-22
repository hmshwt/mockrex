# Phase 5 Plan: YAML Scenario Runner

## What Has Been Built So Far
- Interface/struct detection and analysis (Phase 1)
- Builder generation and fixture registry (Phase 2)
- Fixture loading from YAML (Phase 3)
- Mock generation for all interfaces (Phase 4)

## Where to Find Previous Code
- `/internal/mockrex/` — complete generator
- `/test/builders/gen_builders.go` — generated builders with registry
- `/internal/domain/ports/**/mocks/gen_mocks.go` — generated mocks
- `/examples/mockapp/test/builders/` — example builders
- `/examples/mockapp/test/fixtures.yaml` — example fixtures

## What You Need to Implement
- `internal/testrunner/runner.go` — scenario loading and execution
- `internal/testrunner/assert.go` — assertion helpers
- `internal/testrunner/fixtures.go` — already implemented in Phase 3

## Scenario Data Structure
```go
type Scenario struct {
    Name               string                 `yaml:"name"`
    Input              map[string]interface{} `yaml:"input"`
    Fixtures           map[string]string      `yaml:"fixtures"`
    ExpectOutput       map[string]interface{} `yaml:"expect_output"`
    ExpectOutputFields map[string]interface{} `yaml:"expect_output_fields"`
    ExpectError        *ErrorExpectation      `yaml:"expect_error"`
    ExpectCalls        map[string]int         `yaml:"expect_calls"`
}

type ErrorExpectation struct {
    Type            string `yaml:"type"`
    MessageContains string `yaml:"message_contains"`
}
```

## Core Functions to Implement

### `LoadScenarios(yamlPath string) ([]Scenario, error)`
- Unmarshal YAML file into `[]Scenario`
- Validate each scenario:
  - `name` is required and non-empty
  - Only one of: `expect_output`, `expect_output_fields`, `expect_error`
  - If none: valid (smoke test) but log warning
  - Mutual exclusivity: cannot have multiple expect blocks

### `UnmarshalInput(t *testing.T, input map[string]interface{}, v interface{})`
- Marshal `input` map to JSON
- Unmarshal JSON into typed struct `v`
- Enables YAML → Go struct conversion

### `Assert(t *testing.T, sc Scenario, output interface{}, err error)`
- Check `ExpectError` first if set
- Then check `ExpectOutput` (full deep-equal) if set
- Then check `ExpectOutputFields` (partial match) if set
- Print helpful diffs on failure

### `assertFullEqual(t *testing.T, expected, actual interface{})`
- Deep equality check via `reflect.DeepEqual`
- Print structured diff on failure

### `assertPartialFields(t *testing.T, expected map[string]interface{}, actual interface{})`
- Support dot-notation paths: `"user.id"`, `"items[0].name"`
- Traverse actual struct using reflection
- Compare each expected field
- Fail with clear message if path not found or value mismatch

### `RunScenarios(t *testing.T, yamlPath string, execute func(t *testing.T, sc Scenario))`
- Load scenarios from YAML
- Run each scenario as a subtest via `t.Run(sc.Name, ...)`
- Call `execute(t, sc)` for each scenario
- Handle load failures with `t.Fatalf`

## Validation Rules
1. **Name required**: scenarios without `name` fail to load
2. **Mutual exclusivity**: `expect_output`, `expect_output_fields`, `expect_error` are mutually exclusive
3. **Smoke tests**: scenarios with no expect blocks are valid but emit a warning
4. **Fixtures optional**: scenarios can omit `fixtures` block

## Partial Field Matching
Support these path formats in `expect_output_fields`:
- Simple field: `"id"`, `"name"`
- Nested: `"user.profile.age"`
- Array index: `"items[0].name"`, `"users[2].email"`
- Nested array: `"data[0].items[1].field"`

## Assertion Logic Flow
```
1. If ExpectError is set:
   - Assert err != nil
   - If MessageContains set: assert error message contains substring
   - If Type set: assert error type matches (string comparison)

2. Else if ExpectOutput is set:
   - Assert err == nil
   - Deep equality compare output vs ExpectOutput

3. Else if ExpectOutputFields is set:
   - Assert err == nil
   - For each path in ExpectOutputFields:
     - Traverse actual output to find field
     - Compare values
```

## What to Test
- `TestLoadScenarios_ParsesValidYAML` — successfully loads scenarios
- `TestLoadScenarios_MutualExclusivity_ExpectOutputAndFields` — rejects conflicting expectations
- `TestLoadScenarios_MissingName` — rejects scenarios without names
- `TestScenario_UnmarshalInput_TypedStruct` — converts input map to struct
- `TestAssert_FullEquality_Pass` — full match succeeds
- `TestAssert_FullEquality_Fail_PrintsDiff` — full match failure shows diff
- `TestAssert_PartialFields_Pass` — partial match succeeds
- `TestAssert_PartialFields_NestedPath` — supports dot notation
- `TestAssert_PartialFields_ArrayIndex` — supports array indexing
- `TestAssert_PartialFields_MissingPath_Fails` — fails clearly when path not found
- `TestAssert_ErrorExpectation_Pass` — error expectations work
- `TestAssert_ErrorExpectation_WrongMessage_Fails` — message mismatch fails
- `TestRunScenarios_RunsEachAsSubtest` — creates subtests correctly
- `TestRunScenarios_LoadFailure_Fatals` — handles bad YAML gracefully

## Example Scenario YAML
```yaml
# test/scenarios/user_service/get_user_test.yaml
- name: "Happy path — existing user"
  input:
    user_id: "user-123"
  fixtures:
    UserRepo.GetUser: "users.validUserA"
  expect_output:
    id: "user-123"
    name: "Alice"

- name: "User not found"
  input:
    user_id: "unknown-id"
  fixtures:
    UserRepo.GetUser: "users.notFound"
  expect_error:
    message_contains: "not found"

- name: "Partial match — only check role"
  input:
    user_id: "admin-001"
  fixtures:
    UserRepo.GetUser: "users.adminUser"
  expect_output_fields:
    role: "admin"

- name: "Nested field check"
  input:
    user_id: "user-123"
  fixtures:
    UserRepo.GetUser: "users.validUserA"
  expect_output_fields:
    "profile.settings.theme": "dark"
```

## Success Criteria
- All scenarios load from YAML
- Validation rules enforced correctly
- UnmarshalInput converts maps to structs
- All assertion modes work (full, partial, error)
- Subtests run correctly via RunScenarios
- Helpful error messages on failures
- All test scenarios pass

---

When done, hand off to Phase 6 engineer.
