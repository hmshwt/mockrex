package testrunner

import (
	"fmt"
	"testing"
)

type TestStruct struct {
	Name    string
	Profile struct {
		Age int
	}
	Items []string
}

func TestAssert_FullEquality(t *testing.T) {
	actual := TestStruct{Name: "Alice"}
	actual.Profile.Age = 30
	actual.Items = []string{"a", "b"}

	expected := map[string]interface{}{
		"Name": "Alice",
		"Profile": map[string]interface{}{
			"Age": 30,
		},
		"Items": []interface{}{"a", "b"},
	}

	sc := Scenario{Name: "Full Equality", ExpectOutput: expected}
	Assert(t, sc, actual, nil)
}

func TestAssert_PartialFields(t *testing.T) {
	actual := TestStruct{Name: "Alice"}
	actual.Profile.Age = 30
	actual.Items = []string{"a", "b"}

	expected := map[string]interface{}{
		"Name":            "Alice",
		"Profile.Age":     30,
		"Items[0]":        "a",
		"Items[1]":        "b",
	}

	sc := Scenario{Name: "Partial Fields", ExpectOutputFields: expected}
	Assert(t, sc, actual, nil)
}

func TestAssert_ErrorExpectation(t *testing.T) {
	err := fmt.Errorf("something went wrong: not found")
	
	sc := Scenario{
		Name: "Error Check",
		ExpectError: &ErrorExpectation{
			MessageContains: "not found",
		},
	}
	
	Assert(t, sc, nil, err)
}

func TestGetValueAtPath(t *testing.T) {
	data := TestStruct{Name: "Alice"}
	data.Profile.Age = 30
	data.Items = []string{"a", "b"}

	tests := []struct {
		path     string
		expected interface{}
	}{
		{"Name", "Alice"},
		{"Profile.Age", 30},
		{"Items[0]", "a"},
		{"Items[1]", "b"},
	}

	for _, tt := range tests {
		val, err := getValueAtPath(data, tt.path)
		if err != nil {
			t.Errorf("path %q failed: %v", tt.path, err)
			continue
		}
		if val != tt.expected {
			t.Errorf("path %q: expected %v, got %v", tt.path, tt.expected, val)
		}
	}
}
