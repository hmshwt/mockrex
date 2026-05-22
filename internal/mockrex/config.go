package mockrex

import "flag"

// Config holds the configuration for the mockrex generator.
type Config struct {
	Packages    []string
	DryRun      bool
	BuildersOut string
	ForceTyped  bool
}

// ParseFlags parses CLI flags and returns a Config.
func ParseFlags(args []string) (*Config, error) {
	var cfg Config

	fs := flag.NewFlagSet("mockrex", flag.ContinueOnError)
	fs.Var(&stringSliceValue{&cfg.Packages}, "packages", "Package patterns to load (e.g., ./internal/...)")
	fs.BoolVar(&cfg.DryRun, "dry-run", false, "Print found interfaces and structs without generating code")
	fs.StringVar(&cfg.BuildersOut, "builders-out", "test/builders/gen_builders.go", "Path to output generated builders")
	fs.BoolVar(&cfg.ForceTyped, "typed", false, "Force generation of typed mocks even for exported-only interfaces")

	if err := fs.Parse(args); err != nil {
		return nil, err
	}

	return &cfg, nil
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
		return ""
	}
	return ""
}
