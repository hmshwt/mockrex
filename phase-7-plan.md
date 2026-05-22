# Phase 7 Plan: Call Recording & Assertion

## What Has Been Built So Far
- Complete generator with all templates (Phases 1-6)
- Mock generation with call recording scaffolding (Phase 4)
- ApplyFixtures wires YAML fixtures to mocks (Phase 6)
- Scenario runner executes tests and asserts outputs (Phase 5)

## Where to Find Previous Code
- `/internal/mockrex/templates/mock.tmpl` — has basic call recording
- `/internal/mockrex/templates/apply_fixtures.tmpl` — needs AssertCalls function
- `/internal/testrunner/runner.go` — scenario runner
- `/examples/mockapp/**/mocks/gen_mocks.go` — generated mocks

## What You Need to Implement
- Finalize call recording in `mock.tmpl` (already scaffolded, needs assertion helpers)
- Add assertion helper methods to generated typed mocks
- Add `AssertCalls` function to `apply_fixtures.tmpl`
- Wire up `expect_calls` support in scenario runner

## Call Recording (Already Exists)

From Phase 4, typed mocks already have:
```go
type UserRepoMock struct {
    t  *testing.T
    mu sync.RWMutex
    
    GetUserFn  func(ctx context.Context, id string) (*entity.User, error)
    GetUserCalls []UserRepoMock_GetUser_Call  // already recording
}

type UserRepoMock_GetUser_Call struct {
    Ctx context.Context
    ID  string
}
```

Methods already record calls:
```go
func (m *UserRepoMock) GetUser(ctx context.Context, id string) (*entity.User, error) {
    m.mu.Lock()
    m.GetUserCalls = append(m.GetUserCalls, UserRepoMock_GetUser_Call{Ctx: ctx, ID: id})
    m.mu.Unlock()
    // ... rest of method
}
```

## What to Add: Assertion Helpers

For each method on each typed mock, generate:

### `AssertXxxCalledTimes`
```go
func (m *UserRepoMock) AssertGetUserCalledTimes(t *testing.T, n int) {
    t.Helper()
    m.mu.RLock()
    got := len(m.GetUserCalls)
    m.mu.RUnlock()
    if got != n {
        t.Errorf("UserRepoMock.GetUser: expected %d calls, got %d", n, got)
    }
}
```

### `AssertXxxNotCalled`
```go
func (m *UserRepoMock) AssertGetUserNotCalled(t *testing.T) {
    t.Helper()
    m.AssertGetUserCalledTimes(t, 0)
}
```

### `AssertXxxCalledWith` (for single-arg methods)
```go
func (m *UserRepoMock) AssertGetUserCalledWith(t *testing.T, id string) {
    t.Helper()
    m.mu.RLock()
    calls := m.GetUserCalls
    m.mu.RUnlock()
    if len(calls) == 0 {
        t.Errorf("UserRepoMock.GetUser: never called")
        return
    }
    last := calls[len(calls)-1]
    if last.ID != id {
        t.Errorf("UserRepoMock.GetUser: last call had id=%q, want %q", last.ID, id)
    }
}
```

### `AssertXxxCalledWith` (for multi-arg methods)
```go
func (m *PaymentGatewayMock) AssertChargeCalledWith(t *testing.T, id unexportedID, amount int64) {
    t.Helper()
    m.mu.RLock()
    calls := m.ChargeCalls
    m.mu.RUnlock()
    if len(calls) == 0 {
        t.Errorf("PaymentGatewayMock.Charge: never called")
        return
    }
    last := calls[len(calls)-1]
    if last.ID != id {
        t.Errorf("PaymentGatewayMock.Charge: last call had id=%v, want %v", last.ID, id)
    }
    if last.Amount != amount {
        t.Errorf("PaymentGatewayMock.Charge: last call had amount=%d, want %d", last.Amount, amount)
    }
}
```

## AssertCalls in apply_fixtures.go

Generate a helper that checks `expect_calls` from scenario YAML:

```go
func AssertCalls(t *testing.T, mock *UserRepoMock, callExpectations map[string]int) {
    t.Helper()
    for method, n := range callExpectations {
        switch method {
        case "UserRepo.GetUser":
            mock.AssertGetUserCalledTimes(t, n)
        case "UserRepo.SaveUser":
            mock.AssertSaveUserCalledTimes(t, n)
        default:
            t.Errorf("AssertCalls: unknown method %q", method)
        }
    }
}
```

## Universal Mock Assertions

For universal mocks, generate generic assertion helpers:

```go
func (m *UniversalMock) AssertCalledTimes(t *testing.T, method string, n int) {
    t.Helper()
    m.mu.RLock()
    calls, ok := m.calls[method]
    m.mu.RUnlock()
    got := 0
    if ok {
        got = len(calls)
    }
    if got != n {
        t.Errorf("UniversalMock: expected %d calls to %q, got %d", n, method, got)
    }
}

func (m *UniversalMock) AssertNotCalled(t *testing.T, method string) {
    t.Helper()
    m.AssertCalledTimes(t, method, 0)
}
```

## Wire Up expect_calls in Scenario Runner

Update `internal/testrunner/assert.go` to handle `ExpectCalls`:

```go
func (sc *Scenario) Assert(t *testing.T, output interface{}, err error) {
    t.Helper()
    
    // Existing error/output assertions...
    
    // New: call count assertions
    if len(sc.ExpectCalls) > 0 {
        t.Error("expect_calls is not yet supported in Assert() — use AssertCalls helper directly")
    }
}
```

Test runners should call `AssertCalls` directly:
```go
func TestGetUser_Scenarios(t *testing.T) {
    testrunner.RunScenarios(t, "get_user_test.yaml", func(t *testing.T, sc testrunner.Scenario) {
        mock := portmocks.NewUserRepoMock(t)
        portmocks.ApplyFixtures(t, mock, sc.Fixtures)
        
        svc := user.NewGetUserUseCase(mock)
        var input user.GetUserInput
        sc.UnmarshalInput(t, &input)
        output, err := svc.Execute(context.Background(), input)
        
        sc.Assert(t, output, err)
        portmocks.AssertCalls(t, mock, sc.ExpectCalls)
    })
}
```

## Template Updates

### mock.tmpl
Add assertion method generation block:
```go
{{range .Methods}}
{{- if .HasParams }}
func (m *{{$.InterfaceName}}Mock) Assert{{.Name}}CalledWith(t *testing.T, {{.ParamList}}) {
    t.Helper()
    m.mu.RLock()
    calls := m.{{.Name}}Calls
    m.mu.RUnlock()
    if len(calls) == 0 {
        t.Errorf("{{$.InterfaceName}}Mock.{{.Name}}: never called")
        return
    }
    last := calls[len(calls)-1]
    {{range .Params}}
    if last.{{.Name}} != {{.Name}} {
        t.Errorf("{{$.InterfaceName}}Mock.{{.Name}}: last call had {{.Name}}=%v, want %v", last.{{.Name}}, {{.Name}})
    }
    {{end}}
}
{{- end}}
{{end}}
```

### apply_fixtures.tmpl
Add AssertCalls function generation:
```go
func AssertCalls(t *testing.T, mock *{{.InterfaceName}}Mock, callExpectations map[string]int) {
    t.Helper()
    for method, n := range callExpectations {
        switch method {
        {{range .Methods}}
        case "{{$.QualifiedName}}":
            mock.Assert{{.Name}}CalledTimes(t, n)
        {{end}}
        default:
            t.Errorf("AssertCalls: unknown method %q", method)
        }
    }
}
```

## What to Test

### Typed Mock Assertions
- `TestCallRecording_RecordsArgs` — method calls are captured with correct args
- `TestCallRecording_ThreadSafe` — 10 goroutines calling mock concurrently, no races
- `TestAssertCalledTimes_Pass` — correct count passes
- `TestAssertCalledTimes_Fail_PrintsCount` — wrong count fails with helpful message
- `TestAssertCalledWith_Pass` — correct args pass
- `TestAssertCalledWith_FailsWhenNeverCalled` — clear error when method not called
- `TestAssertCalledWith_FailsWhenArgsDiffer` — shows expected vs actual
- `TestAssertCalledNotCalled_Pass` — zero calls passes
- `TestAssertCalledNotCalled_Fail` — non-zero calls fails

### Universal Mock Assertions
- `TestUniversalAssertCalledTimes_Pass`
- `TestUniversalAssertCalledTimes_Fail`
- `TestUniversalAssertNotCalled_Pass`

### YAML Integration
- `TestYAML_ExpectCalls_Pass` — scenario with expect_calls passes
- `TestYAML_ExpectCalls_FailsWhenCountWrong` — scenario fails when count mismatch
- `TestYAML_ExpectCalls_MultipleMethods` — checks multiple methods

### Thread Safety
- `TestCallRecording_ThreadSafe` — 100 goroutines, verify call count and no races
- Run with `go test -race`

## Example Scenario with expect_calls
```yaml
- name: "Cache hit — repo not called"
  input:
    user_id: "user-123"
  fixtures:
    Cache.Get: "cache.cachedUser"
  expect_output:
    id: "user-123"
  expect_calls:
    Cache.Get: 1
    UserRepo.GetUser: 0
```

## Success Criteria
- All assertion methods generated for typed mocks
- AssertCalls function generated for each interface
- Universal mock has generic assertion helpers
- expect_counts in scenario YAML works correctly
- Thread-safe call recording verified with race detector
- All test scenarios pass

---

When done, hand off to Phase 8 engineer.
