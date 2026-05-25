package template

import (
	"testing"
	"text/template"
)

func TestRenderTemplate(t *testing.T) {
	tmpl := "package test\n\nfunc Hello() string { return \"{{.}}\" }"
	data := "world"

	formatted, err := RenderTemplate("test", tmpl, data, template.FuncMap{})
	if err != nil {
		t.Fatalf("RenderTemplate failed: %v", err)
	}

	if len(formatted) == 0 {
		t.Error("RenderTemplate returned empty output")
	}
}

func TestRenderTemplateRaw(t *testing.T) {
	tmpl := "Hello, {{.}}"
	data := "world"

	raw, err := RenderTemplateRaw("test", tmpl, data, template.FuncMap{})
	if err != nil {
		t.Fatalf("RenderTemplateRaw failed: %v", err)
	}

	if string(raw) != "Hello, world" {
		t.Errorf("Expected 'Hello, world', got %q", string(raw))
	}
}
