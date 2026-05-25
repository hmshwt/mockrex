package mockrex

import (
	"os"
	"testing"
)

func TestConfig_Phase9Fields(t *testing.T) {
	// Test default values when config file doesn't exist
	cfg, err := LoadConfig("nonexistent.yaml")
	if err != nil {
		t.Fatalf("LoadConfig failed: %v", err)
	}

	// Check defaults
	if cfg.OutputTemplate != "" {
		t.Errorf("Expected empty OutputTemplate, got %q", cfg.OutputTemplate)
	}
	if cfg.BuildersOut != "" {
		t.Errorf("Expected empty BuildersOut, got %q", cfg.BuildersOut)
	}
	if cfg.FixturesFile != "" {
		t.Errorf("Expected empty FixturesFile, got %q", cfg.FixturesFile)
	}
	if len(cfg.Packages) != 0 {
		t.Errorf("Expected empty Packages, got %v", cfg.Packages)
	}

	// Test that defaults are set correctly in ParseFlags
	cfg, err = ParseFlags([]string{})
	if err != nil {
		t.Fatalf("ParseFlags failed: %v", err)
	}

	if cfg.OutputTemplate != "{{.PkgDir}}/mocks/gen_mocks.go" {
		t.Errorf("Expected default OutputTemplate, got %q", cfg.OutputTemplate)
	}
	if cfg.BuildersOut != "test/builders/gen_builders.go" {
		t.Errorf("Expected default BuildersOut, got %q", cfg.BuildersOut)
	}
	if cfg.FixturesFile != "test/fixtures.yaml" {
		t.Errorf("Expected default FixturesFile, got %q", cfg.FixturesFile)
	}
	if len(cfg.Packages) != 1 || cfg.Packages[0] != "./internal/..." {
		t.Errorf("Expected default packages ['./internal/...'], got %v", cfg.Packages)
	}
}

func TestConfig_LoadPhase9Config(t *testing.T) {
	// Create a test config file
	configContent := `
packages:
  - ./internal/domain/ports/...
  - ./internal/application/...

output_template: "{{.PkgDir}}/mocks/gen_mocks.go"
builders_output: "test/builders/gen_builders.go"
fixtures_file: "test/fixtures.yaml"

fixture_builder_map:
  users: "*entity.User"
  orders: "*entity.Order"

exclude_interfaces:
  - "InternalHelper"
  - "DebugLogger"

force_typed: false
insert_go_generate: true
`

	tmpfile, err := os.CreateTemp("", "mockrex-test-*.yaml")
	if err != nil {
		t.Fatalf("Failed to create temp file: %v", err)
	}
	defer os.Remove(tmpfile.Name())

	if _, err := tmpfile.WriteString(configContent); err != nil {
		t.Fatalf("Failed to write config: %v", err)
	}
	tmpfile.Close()

	// Load the config
	cfg, err := LoadConfig(tmpfile.Name())
	if err != nil {
		t.Fatalf("LoadConfig failed: %v", err)
	}

	// Verify all fields
	if len(cfg.Packages) != 2 {
		t.Errorf("Expected 2 packages, got %d", len(cfg.Packages))
	}
	if cfg.Packages[0] != "./internal/domain/ports/..." {
		t.Errorf("Expected first package './internal/domain/ports/...', got %s", cfg.Packages[0])
	}
	if cfg.OutputTemplate != "{{.PkgDir}}/mocks/gen_mocks.go" {
		t.Errorf("Expected OutputTemplate, got %q", cfg.OutputTemplate)
	}
	if cfg.BuildersOut != "test/builders/gen_builders.go" {
		t.Errorf("Expected builders_output, got %q", cfg.BuildersOut)
	}
	if cfg.FixturesFile != "test/fixtures.yaml" {
		t.Errorf("Expected fixtures_file, got %q", cfg.FixturesFile)
	}
	if len(cfg.FixtureBuilderMap) != 2 {
		t.Errorf("Expected 2 fixture builder mappings, got %d", len(cfg.FixtureBuilderMap))
	}
	if cfg.FixtureBuilderMap["users"] != "*entity.User" {
		t.Errorf("Expected users mapping, got %q", cfg.FixtureBuilderMap["users"])
	}
	if len(cfg.ExcludeInterfaces) != 2 {
		t.Errorf("Expected 2 excluded interfaces, got %d", len(cfg.ExcludeInterfaces))
	}
	if cfg.ExcludeInterfaces[0] != "InternalHelper" {
		t.Errorf("Expected first excluded interface 'InternalHelper', got %s", cfg.ExcludeInterfaces[0])
	}
	if cfg.ForceTyped {
		t.Error("Expected force_typed to be false")
	}
	if !cfg.InsertGoGenerate {
		t.Error("Expected insert_go_generate to be true")
	}
}
