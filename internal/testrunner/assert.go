package testrunner

import (
	"fmt"
	"reflect"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"
)

// Assert evaluates a scenario's expectations against actual output and error.
func Assert(t *testing.T, sc Scenario, output interface{}, err error) {
	t.Helper()

	if sc.ExpectError != nil {
		assertError(t, sc.ExpectError, err)
		return
	}

	if err != nil {
		t.Fatalf("scenario %q: expected no error, but got: %v", sc.Name, err)
	}

	if sc.ExpectOutput != nil {
		assertFullEqual(t, sc.ExpectOutput, output)
	}

	if sc.ExpectOutputFields != nil {
		assertPartialFields(t, sc.ExpectOutputFields, output)
	}
}

func assertError(t *testing.T, expected *ErrorExpectation, actual error) {
	t.Helper()
	if actual == nil {
		t.Fatal("expected an error, but got nil")
	}

	if expected.MessageContains != "" {
		if !strings.Contains(actual.Error(), expected.MessageContains) {
			t.Errorf("error message mismatch\nexpected to contain: %q\ngot: %q", expected.MessageContains, actual.Error())
		}
	}

	if expected.Type != "" {
		actualType := reflect.TypeOf(actual).String()
		// Handle pointer vs non-pointer type names gracefully
		if actualType != expected.Type && strings.TrimPrefix(actualType, "*") != expected.Type {
			t.Errorf("error type mismatch\nexpected: %q\ngot: %q", expected.Type, actualType)
		}
	}
}

func assertFullEqual(t *testing.T, expected map[string]interface{}, actual interface{}) {
	t.Helper()

	// Convert actual to a map[string]interface{} via JSON or reflection to compare easily with expected map
	// However, it's better to use cmp.Diff if we can.
	// We'll use a trick: convert expected map back to a struct of same type as actual if possible,
	// or just compare as maps.
	
	// For simplicity, let's use a common format for both.
	actualMap := structToMap(actual)

	if diff := cmp.Diff(expected, actualMap); diff != "" {
		t.Errorf("output mismatch (-want +got):\n%s", diff)
	}
}

func assertPartialFields(t *testing.T, expected map[string]interface{}, actual interface{}) {
	t.Helper()
	for path, expectedValue := range expected {
		actualValue, err := getValueAtPath(actual, path)
		if err != nil {
			t.Errorf("failed to get value at path %q: %v", path, err)
			continue
		}

		if diff := cmp.Diff(expectedValue, actualValue); diff != "" {
			t.Errorf("field mismatch at path %q (-want +got):\n%s", path, diff)
		}
	}
}

// structToMap is a helper to convert any struct/slice to a map/slice of maps for comparison.
// It uses reflection to avoid external dependencies like json.
func structToMap(v interface{}) interface{} {
	rv := reflect.ValueOf(v)
	if !rv.IsValid() {
		return nil
	}

	for rv.Kind() == reflect.Ptr || rv.Kind() == reflect.Interface {
		if rv.IsNil() {
			return nil
		}
		rv = rv.Elem()
	}

	switch rv.Kind() {
	case reflect.Struct:
		m := make(map[string]interface{})
		t := rv.Type()
		for i := 0; i < rv.NumField(); i++ {
			f := rv.Field(i)
			if !f.CanInterface() {
				continue // skip unexported
			}
			name := t.Field(i).Name
			// Respect json tags if present
			if tag := t.Field(i).Tag.Get("json"); tag != "" {
				name = strings.Split(tag, ",")[0]
				if name == "-" {
					continue
				}
			}
			m[name] = structToMap(f.Interface())
		}
		return m
	case reflect.Slice, reflect.Array:
		s := make([]interface{}, rv.Len())
		for i := 0; i < rv.Len(); i++ {
			s[i] = structToMap(rv.Index(i).Interface())
		}
		return s
	case reflect.Map:
		m := make(map[string]interface{})
		for _, key := range rv.MapKeys() {
			m[fmt.Sprint(key.Interface())] = structToMap(rv.MapIndex(key).Interface())
		}
		return m
	default:
		return v
	}
}

var arrayIndexRegex = regexp.MustCompile(`^(.+)\[(\d+)\]$`)

func getValueAtPath(v interface{}, path string) (interface{}, error) {
	parts := strings.Split(path, ".")
	curr := reflect.ValueOf(v)

	for _, part := range parts {
		for curr.Kind() == reflect.Ptr || curr.Kind() == reflect.Interface {
			if curr.IsNil() {
				return nil, fmt.Errorf("nil encountered at part %q", part)
			}
			curr = curr.Elem()
		}

		// Handle array index in part, e.g., "items[0]"
		if matches := arrayIndexRegex.FindStringSubmatch(part); matches != nil {
			fieldName := matches[1]
			index, _ := strconv.Atoi(matches[2])

			field := getField(curr, fieldName)
			if !field.IsValid() {
				return nil, fmt.Errorf("field %q not found", fieldName)
			}
			curr = field
			for curr.Kind() == reflect.Ptr || curr.Kind() == reflect.Interface {
				if curr.IsNil() {
					return nil, fmt.Errorf("nil encountered at index %d of %q", index, fieldName)
				}
				curr = curr.Elem()
			}
			if curr.Kind() != reflect.Slice && curr.Kind() != reflect.Array {
				return nil, fmt.Errorf("field %q is not a slice or array, but %v", fieldName, curr.Kind())
			}
			if index < 0 || index >= curr.Len() {
				return nil, fmt.Errorf("index %d out of bounds for field %q (len %d)", index, fieldName, curr.Len())
			}
			curr = curr.Index(index)
		} else {
			field := getField(curr, part)
			if !field.IsValid() {
				return nil, fmt.Errorf("field %q not found", part)
			}
			curr = field
		}
	}

	if !curr.IsValid() {
		return nil, nil
	}
	return curr.Interface(), nil
}

func getField(v reflect.Value, name string) reflect.Value {
	if v.Kind() != reflect.Struct {
		return reflect.Value{}
	}

	// Try by name first
	f := v.FieldByName(name)
	if f.IsValid() {
		return f
	}

	// Try by JSON tag
	t := v.Type()
	for i := 0; i < v.NumField(); i++ {
		field := t.Field(i)
		tag := field.Tag.Get("json")
		if tag != "" {
			tagName := strings.Split(tag, ",")[0]
			if tagName == name {
				return v.Field(i)
			}
		}
	}

	return reflect.Value{}
}
