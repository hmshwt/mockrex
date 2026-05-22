# Project Specification: UniversalMocker

## 1. Objective
To develop a high-velocity testing framework that eliminates mock boilerplate and enables "Scenario-Based Testing." The goal is to allow developers (and AI agents) to define test cases purely as data (YAML) referencing named "Fixtures," reducing the friction of testing complex business logic to near zero.

## 2. High-Level Architecture
The system consists of three core components:
1.  **Code Generator (`genmock`):** Scans Domain Ports and generates a single, map-based mock implementation.
2.  **Fixture Registry:** A strongly-typed Go library holding reusable test data entities.
3.  **Test Glue Library:** Helpers to bind YAML scenarios to the Universal Mock and Fixture Registry.

## 3. Component Specifications

### 3.1. Code Generator (`cmd/genmock`)
**Purpose:** Create a single struct that implements all interfaces in `internal/domain/ports`.

**Input:** Directory path to `internal/domain/ports`.
**Output:** `test/mocks/universal_mock.go`.

**Implementation Details:**
*   Use `go/parser` and `go/types` to inspect all interfaces.
*   Generate a struct `UniversalMock` containing:
    *   `t *testing.T`
    *   `Stub map[string]Result`
*   For every interface method found, generate an implementation that:
    1.  Constructs a key in the format `InterfaceName.MethodName`.
    2.  Looks up this key in the `Stub` map.
    3.  Performs a type assertion on `Result.Data` to match the method's return signature.
    4.  Returns `Result.Err`.

**Signature of Generated Mock:**
```go
type Result struct {
    Data interface{}
    Err  error
}

type UniversalMock struct {
    t    *testing.T
    Stub map[string]Result
}
```

### 3.2. Fixture Registry (`test/fixtures`)
**Purpose:** Centralized, strongly-typed definitions of reusable test data.

**Implementation Details:**
*   Standard Go package.
*   Exported `map` variables where keys are string identifiers and values are Domain Entities or DTOs.
*   Example: `fixtures.Users["validUserA"]` returns `*entity.User`.

### 3.3. Scenario Definition (`test/scenarios/*.yaml`)
**Purpose:** Define test inputs, outputs, and behavior wiring without code.

**Schema:**
```yaml
- name: "Scenario Name"
  input: { ... }                # Map matching Usecase Input struct
  expect_output: { ... }        # Map matching Usecase Output struct
  expect_error: "string"        # Optional
  fixtures:                     # Key: "Interface.Method", Value: "FixtureName"
    UserRepo.GetUser: "validUserA"
    PaymentGateway.Charge: "cardDeclined"
```

### 3.4. Test Helper Library (`test/helpers`)
**Purpose:** Orchestrate the loading of YAML and population of the Mock.

**Key Function:**
`ApplyFixtures(t *testing.T, mock *UniversalMock, fixtureMap map[string]string)`

**Logic Flow:**
1.  Iterate over `fixtureMap`.
2.  For each `fixtureName`, look it up in the global Fixture Registry (e.g., `fixtures.Users[name]`).
3.  Set `mock.Stub[methodName] = mocks.Result{Data: fixtureData}`.

## 4. Prototype Deliverables

1.  **`cmd/genmock/main.go`**: Functional CLI tool that generates the mock file.
2.  **`test/mocks/universal_mock.go`**: The generated output (auto-generated).
3.  **`test/helpers/fixture.go`**: The `ApplyFixtures` logic.
4.  **Example Test Case**: A `.go` file demonstrating loading a YAML scenario and running a UseCase using the generated mock.

## 5. Success Criteria
*   A developer can add a new test case by adding 5 lines to a YAML file.
*   The mock supports dynamic switching of return values based on string keys.
*   Type safety is preserved (the generator ensures the mock matches the port interface exactly).

