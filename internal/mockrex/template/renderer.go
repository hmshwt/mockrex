package template

import (
	"bytes"
	"text/template"

	goimports "golang.org/x/tools/imports"
)

// RenderTemplate parses and executes a template with given data and returns formatted Go code.
// It eliminates the duplicate template rendering code that was previously in writer.go.
//
// Parameters:
//   - name: Template name for error messages
//   - templateStr: The template string to parse
//   - data: Data to pass to the template
//   - funcs: Optional template functions
//
// Returns formatted Go code bytes or an error
func RenderTemplate(name string, templateStr string, data interface{}, funcs template.FuncMap) ([]byte, error) {
	// Parse template with functions
	tmpl, err := template.New(name).Funcs(funcs).Parse(templateStr)
	if err != nil {
		return nil, err
	}

	// Execute template
	var buf bytes.Buffer
	if err := tmpl.Execute(&buf, data); err != nil {
		return nil, err
	}

	// Format with goimports
	formatted, err := goimports.Process(name+".go", buf.Bytes(), &goimports.Options{
		TabWidth:  8,
		TabIndent: true,
		Comments:  true,
	})
	if err != nil {
		return nil, err
	}

	return formatted, nil
}

// RenderTemplateRaw parses and executes a template with given data and returns raw output.
// Use this when you want to combine template output with other content before formatting.
//
// Parameters:
//   - name: Template name for error messages
//   - templateStr: The template string to parse
//   - data: Data to pass to the template
//   - funcs: Optional template functions
//
// Returns raw template output bytes or an error
func RenderTemplateRaw(name string, templateStr string, data interface{}, funcs template.FuncMap) ([]byte, error) {
	// Parse template with functions
	tmpl, err := template.New(name).Funcs(funcs).Parse(templateStr)
	if err != nil {
		return nil, err
	}

	// Execute template
	var buf bytes.Buffer
	if err := tmpl.Execute(&buf, data); err != nil {
		return nil, err
	}

	return buf.Bytes(), nil
}
