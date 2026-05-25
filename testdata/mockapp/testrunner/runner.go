package testrunner

import (
	"encoding/json"
	"fmt"
	"os"
	"testing"

	"gopkg.in/yaml.v3"
)

// Scenario represents a single test case defined in YAML.
type Scenario struct {
	Name               string                 `yaml:"name"`
	Input              map[string]interface{} `yaml:"input"`
	Fixtures           map[string]string      `yaml:"fixtures"`
	ExpectOutput       map[string]interface{} `yaml:"expect_output"`
	ExpectOutputFields map[string]interface{} `yaml:"expect_output_fields"`
	ExpectError        *ErrorExpectation      `yaml:"expect_error"`
	ExpectCalls        map[string]int         `yaml:"expect_calls"`
}

// ErrorExpectation defines expected error properties.
type ErrorExpectation struct {
	Type            string `yaml:"type"`
	MessageContains string `yaml:"message_contains"`
}

// LoadScenarios reads scenarios from a YAML file.
func LoadScenarios(yamlPath string) ([]Scenario, error) {
	data, err := os.ReadFile(yamlPath)
	if err != nil {
		return nil, fmt.Errorf("failed to read scenario file: %w", err)
	}

	var scenarios []Scenario
	if err := yaml.Unmarshal(data, &scenarios); err != nil {
		return nil, fmt.Errorf("failed to unmarshal scenarios: %w", err)
	}

	for i, sc := range scenarios {
		if sc.Name == "" {
			return nil, fmt.Errorf("scenario #%d is missing a name", i+1)
		}

		// Validation: Mutual exclusivity
		count := 0
		if sc.ExpectOutput != nil {
			count++
		}
		if sc.ExpectOutputFields != nil {
			count++
		}
		if sc.ExpectError != nil {
			count++
		}

		if count > 1 {
			return nil, fmt.Errorf("scenario %q: expect_output, expect_output_fields, and expect_error are mutually exclusive", sc.Name)
		}
	}

	return scenarios, nil
}

// UnmarshalInput converts a map to a typed struct using JSON as an intermediary.
func UnmarshalInput(t *testing.T, input map[string]interface{}, v interface{}) {
	t.Helper()
	data, err := json.Marshal(input)
	if err != nil {
		t.Fatalf("failed to marshal input: %v", err)
	}
	if err := json.Unmarshal(data, v); err != nil {
		t.Fatalf("failed to unmarshal input into %T: %v", v, err)
	}
}

// RunScenarios loads scenarios from YAML and executes the provided function for each.
func RunScenarios(t *testing.T, yamlPath string, execute func(t *testing.T, sc Scenario)) {
	t.Helper()
	scenarios, err := LoadScenarios(yamlPath)
	if err != nil {
		t.Fatalf("failed to load scenarios from %s: %v", yamlPath, err)
	}

	for _, sc := range scenarios {
		t.Run(sc.Name, func(t *testing.T) {
			execute(t, sc)
		})
	}
}
