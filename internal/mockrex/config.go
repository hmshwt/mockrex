package mockrex

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"gopkg.in/yaml.v3"
)

// Config holds the configuration for the mockrex generator.
type Config struct {
	Packages            []string          `yaml:"packages"`
	OutputTemplate      string            `yaml:"output_template"`
	BuildersOut         string            `yaml:"builders_output"`
	FixturesFile        string            `yaml:"fixtures_file"`
	FixtureBuilderMap   map[string]string `yaml:"fixture_builder_map"`
	ExcludeInterfaces   []string          `yaml:"exclude_interfaces"`
	ForceTyped          bool              `yaml:"force_typed"`
	InsertGoGenerate    bool              `yaml:"insert_go_generate"`
	CheckFixtures       bool              `yaml:"check_fixtures"`
	CheckFixturesStrict bool              `yaml:"check_fixtures_strict"`

	// CLI flags (not stored in YAML)
	ShowHelp         bool
	DryRun           bool
	StrictCheck      bool
	WriteFiles       bool   // If true, write generated files to disk; if false, generate in memory only (useful for testing/validation)
	ConfigPath       string // Explicit path to config file (optional)
	PackagesProvided bool   // Track if user explicitly provided packages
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
	// Initialize empty config
	cfg := &Config{
		FixtureBuilderMap: make(map[string]string),
		Packages:          []string{},
	}

	// Set defaults for fields that might not be in config file
	cfg.OutputTemplate = "{{.PkgDir}}/mocks/gen_mocks.go"
	cfg.BuildersOut = "test/builders/gen_builders.go"
	cfg.FixturesFile = "test/fixtures.yaml"
	cfg.Packages = []string{"./internal/..."}

	// Parse all flags in one pass
	fs := flag.NewFlagSet("mockrex", flag.ContinueOnError)

	// Define flags with both short and long versions
	fs.BoolVar(&cfg.ShowHelp, "help", false, "Show help and exit")
	fs.BoolVar(&cfg.ShowHelp, "h", false, "Show help and exit")
	fs.StringVar(&cfg.ConfigPath, "config", "", "Path to mockrex.yaml config file")
	fs.StringVar(&cfg.ConfigPath, "c", "", "Path to mockrex.yaml config file")
	fs.Var(&stringSliceValue{&cfg.Packages}, "packages", "Package patterns to load (e.g., ./internal/...)")
	fs.Var(&stringSliceValue{&cfg.Packages}, "p", "Package patterns to load (e.g., ./internal/...)")
	fs.BoolVar(&cfg.DryRun, "dry-run", false, "Print found interfaces and structs without generating code")
	fs.BoolVar(&cfg.DryRun, "d", false, "Print found interfaces and structs without generating code")
	fs.BoolVar(&cfg.ForceTyped, "typed", false, "Force generation of typed mocks even for exported-only interfaces")
	fs.BoolVar(&cfg.ForceTyped, "t", false, "Force generation of typed mocks even for exported-only interfaces")
	fs.BoolVar(&cfg.InsertGoGenerate, "insert-go-generate", false, "Insert //go:generate comments into source files")
	fs.BoolVar(&cfg.InsertGoGenerate, "i", false, "Insert //go:generate comments into source files")
	fs.BoolVar(&cfg.CheckFixtures, "fixtures-check", false, "Check fixture drift against struct definitions")
	fs.BoolVar(&cfg.CheckFixtures, "f", false, "Check fixture drift against struct definitions")
	fs.BoolVar(&cfg.StrictCheck, "strict", false, "Include detailed drift information")
	fs.BoolVar(&cfg.StrictCheck, "s", false, "Include detailed drift information")

	if err := fs.Parse(args); err != nil {
		return nil, err
	}

	// Load config (explicit path or auto-discovery)
	if cfg.ConfigPath != "" {
		loadedCfg, err := LoadConfig(cfg.ConfigPath)
		if err != nil {
			return nil, fmt.Errorf("failed to load config from %s: %w", cfg.ConfigPath, err)
		}
		// Merge loaded config over defaults (loaded config takes precedence)
		if loadedCfg.Packages != nil {
			cfg.Packages = loadedCfg.Packages
		}
		if loadedCfg.OutputTemplate != "" {
			cfg.OutputTemplate = loadedCfg.OutputTemplate
		}
		if loadedCfg.BuildersOut != "" {
			cfg.BuildersOut = loadedCfg.BuildersOut
		}
		if loadedCfg.FixturesFile != "" {
			cfg.FixturesFile = loadedCfg.FixturesFile
		}
		if loadedCfg.FixtureBuilderMap != nil {
			cfg.FixtureBuilderMap = loadedCfg.FixtureBuilderMap
		}
		if loadedCfg.ExcludeInterfaces != nil {
			cfg.ExcludeInterfaces = loadedCfg.ExcludeInterfaces
		}
		cfg.ForceTyped = loadedCfg.ForceTyped
		cfg.InsertGoGenerate = loadedCfg.InsertGoGenerate
	} else {
		// Auto-discover config
		loadedCfg, err := FindAndLoadConfig(".")
		if err == nil && loadedCfg != nil {
			// Merge discovered config over defaults
			if len(loadedCfg.Packages) > 0 {
				cfg.Packages = loadedCfg.Packages
			}
			if loadedCfg.OutputTemplate != "" {
				cfg.OutputTemplate = loadedCfg.OutputTemplate
			}
			if loadedCfg.BuildersOut != "" {
				cfg.BuildersOut = loadedCfg.BuildersOut
			}
			if loadedCfg.FixturesFile != "" {
				cfg.FixturesFile = loadedCfg.FixturesFile
			}
			if len(loadedCfg.FixtureBuilderMap) > 0 {
				cfg.FixtureBuilderMap = loadedCfg.FixtureBuilderMap
			}
			if loadedCfg.ExcludeInterfaces != nil {
				cfg.ExcludeInterfaces = loadedCfg.ExcludeInterfaces
			}
			if loadedCfg.ForceTyped {
				cfg.ForceTyped = true
			}
			if loadedCfg.InsertGoGenerate {
				cfg.InsertGoGenerate = true
			}
		}
	}

	// Track if packages were explicitly provided via CLI
	hasPackageFlag := false
	for i, arg := range args {
		if arg == "--packages" || arg == "-p" {
			if i+1 < len(args) && !strings.HasPrefix(args[i+1], "-") {
				hasPackageFlag = true
				break
			}
		}
	}

	if fs.NArg() > 0 {
		cfg.Packages = fs.Args()
		cfg.PackagesProvided = true
	}

	if hasPackageFlag {
		cfg.PackagesProvided = true
		// Replace default packages with explicitly provided ones
		if len(cfg.Packages) > 1 {
			// Remove the default "./internal/..." if it was added
			if cfg.Packages[0] == "./internal/..." {
				cfg.Packages = cfg.Packages[1:]
			}
		}
	}

	// Check if any boolean flags were set (other than help)
	flagsSet := cfg.DryRun || cfg.ForceTyped || cfg.InsertGoGenerate || cfg.CheckFixtures || cfg.StrictCheck

	// Show help if no flags/args provided at all
	if !flagsSet && !cfg.PackagesProvided && !cfg.ShowHelp {
		cfg.ShowHelp = true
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
