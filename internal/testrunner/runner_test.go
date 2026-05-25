package testrunner

import (
	"os"
	"testing"
)

func TestLoadScenarios(t *testing.T) {
	content := `
- name: "Valid scenario"
  input:
    id: "123"
  expect_output:
    status: "ok"

- name: "Error scenario"
  expect_error:
    message_contains: "not found"
`
	tmpfile, err := os.CreateTemp("", "scenarios-*.yaml")
	if err != nil {
		t.Fatal(err)
	}
	defer os.Remove(tmpfile.Name())

	if _, err := tmpfile.Write([]byte(content)); err != nil {
		t.Fatal(err)
	}
	if err := tmpfile.Close(); err != nil {
		t.Fatal(err)
	}

	scenarios, err := LoadScenarios(tmpfile.Name())
	if err != nil {
		t.Fatalf("LoadScenarios failed: %v", err)
	}

	if len(scenarios) != 2 {
		t.Errorf("expected 2 scenarios, got %d", len(scenarios))
	}

	if scenarios[0].Name != "Valid scenario" {
		t.Errorf("expected name %q, got %q", "Valid scenario", scenarios[0].Name)
	}
}

func TestLoadScenarios_Validation(t *testing.T) {
	tests := []struct {
		name    string
		content string
	}{
		{
			name: "Missing name",
			content: `
- input:
    id: "123"
`,
		},
		{
			name: "Mutual exclusivity",
			content: `
- name: "Bad"
  expect_output: { "a": 1 }
  expect_error: { "message_contains": "foo" }
`,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tmpfile, _ := os.CreateTemp("", "bad-*.yaml")
			defer os.Remove(tmpfile.Name())
			if err := os.WriteFile(tmpfile.Name(), []byte(tt.content), 0644); err != nil {
				t.Fatalf("failed to write test file: %v", err)
			}

			_, err := LoadScenarios(tmpfile.Name())
			if err == nil {
				t.Error("expected error, but got nil")
			}
		})
	}
}

func TestUnmarshalInput(t *testing.T) {
	type UserInput struct {
		ID   string `json:"id"`
		Age  int    `json:"age"`
		Flag bool   `json:"flag"`
	}

	input := map[string]interface{}{
		"id":   "user-1",
		"age":  30,
		"flag": true,
	}

	var target UserInput
	UnmarshalInput(t, input, &target)

	if target.ID != "user-1" || target.Age != 30 || !target.Flag {
		t.Errorf("unmarshal failed, got: %+v", target)
	}
}
