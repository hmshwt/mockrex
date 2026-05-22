package mockrex

import "flag"

// Config holds the configuration for the mockrex generator.
type Config struct {
	Packages []string
	DryRun   bool
}

// ParseFlags parses CLI flags and returns a Config.
func ParseFlags(args []string) (*Config, error) {
	var cfg Config

	fs := flag.NewFlagSet("mockrex", flag.ContinueOnError)
	fs.Var(&stringSliceValue{&cfg.Packages}, "packages", "Package patterns to load (e.g., ./internal/...)")
	fs.BoolVar(&cfg.DryRun, "dry-run", false, "Print found interfaces and structs without generating code")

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
