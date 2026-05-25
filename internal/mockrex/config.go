package mockrex

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"

	"gopkg.in/yaml.v3"
)

// Config holds the configuration for the mockrex generator.
type Config struct {
	Packages           []string          `yaml:"packages"`
	OutputTemplate      string            `yaml:"output_template"`
	BuildersOut         string            `yaml:"builders_output"`
	FixturesFile        string            `yaml:"fixtures_file"`
	FixtureBuilderMap  map[string]string `yaml:"fixture_builder_map"`
	ExcludeInterfaces   []string          `yaml:"exclude_interfaces"`
	ForceTyped          bool              `yaml:"force_typed"`
	InsertGoGenerate    bool              `yaml:"insert_go_generate"`
	CheckFixtures       bool              `yaml:"check_fixtures"`
	CheckFixturesStrict bool              `yaml:"check_fixtures_strict"`

	// CLI flags (not stored in YAML)
	DryRun              bool
	WriteFiles          bool
}

// FindAndLoadConfig searches for mockrex.yaml in parent directories and loads it.
func FindAndLoadConfig(startDir string) (*Config, error) {
	configDir := startDir
	for configDir != "/" && configDir != "." {
		configPath := filepath.Join(configDir, "mockrex.yaml")
		if _, err := os.Stat(configPath); err == nil {
			cfg, err := LoadConfig(configPath)
			if err == nil && len(cfg.FixtureBuilderMap) > 0 {
				return cfg, nil
			}
		}
		parent := filepath.Dir(configDir)
		if parent == configDir {
			break
		}
		configDir = parent
	}

	// Fallback to local
	return LoadConfig("mockrex.yaml")
}

// LoadConfig parses mockrex.yaml if it exists.
func LoadConfig(path string) (*Config, error) {
	cfg := &Config{
		FixtureBuilderMap: make(map[string]string),
	}
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return cfg, nil // Return empty config if file doesn't exist
		}
		return nil, err
	}
	if err := yaml.Unmarshal(data, cfg); err != nil {
		return nil, err
	}
	return cfg, nil
}

// ParseFlags parses CLI flags and returns a Config.
func ParseFlags(args []string) (*Config, error) {
	cfg, err := FindAndLoadConfig(".")
	if err != nil {
		return nil, err
	}

	// Set defaults for fields that might not be in config file
	if cfg.OutputTemplate == "" {
		cfg.OutputTemplate = "{{.PkgDir}}/mocks/gen_mocks.go"
	}
	if cfg.BuildersOut == "" {
		cfg.BuildersOut = "test/builders/gen_builders.go"
	}
	if cfg.FixturesFile == "" {
		cfg.FixturesFile = "test/fixtures.yaml"
	}
	if cfg.Packages == nil {
		cfg.Packages = []string{"./internal/..."}
	}

	fs := flag.NewFlagSet("mockrex", flag.ContinueOnError)
	fs.Var(&stringSliceValue{&cfg.Packages}, "packages", "Package patterns to load (e.g., ./internal/...)")
	fs.BoolVar(&cfg.DryRun, "dry-run", false, "Print found interfaces and structs without generating code")
	fs.BoolVar(&cfg.ForceTyped, "typed", false, "Force generation of typed mocks even for exported-only interfaces")
	fs.BoolVar(&cfg.InsertGoGenerate, "insert-go-generate", false, "Insert //go:generate comments into source files")
	fs.BoolVar(&cfg.CheckFixtures, "check-fixtures", false, "Check for fixture drift without generating code")
	fs.BoolVar(&cfg.CheckFixturesStrict, "check-fixtures-strict", false, "Fail on unused fixtures (requires --check-fixtures)")

	if err := fs.Parse(args); err != nil {
		return nil, err
	}

	// CLI flags override config file
	if fs.NArg() > 0 {
		// Additional package patterns can be passed as positional args
		for _, arg := range fs.Args() {
			cfg.Packages = append(cfg.Packages, arg)
		}
	}

	return cfg, nil
}

// stringSliceValue implements flag.Value for a string slice.
type stringSliceValue struct {
	target *[]string
}

func (s *stringSliceValue) Set(value string) error {
	*s.target = append(*s.target, value)
	return nil
}

func (s *stringSliceValue) String() string {
	if s.target == nil {
		return "[]"
	}
	return fmt.Sprintf("[%v]", *s.target)
}
