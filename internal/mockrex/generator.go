package mockrex

import (
	"golang.org/x/tools/go/packages"
)

// Generator encapsulates the generation logic for mocks and builders.
type Generator struct {
	pkgs       []*packages.Package
	interfaces []InterfaceInfo
	structs    []StructInfo
	config     *Config
}

// NewGenerator creates a new generator instance.
func NewGenerator(pkgs []*packages.Package, interfaces []InterfaceInfo, structs []StructInfo, config *Config) *Generator {
	return &Generator{
		pkgs:       pkgs,
		interfaces: interfaces,
		structs:    structs,
		config:     config,
	}
}

// GenerateBuilders generates the builder code.
func (g *Generator) GenerateBuilders() ([]byte, error) {
	return WriteBuilders(g.config.BuildersOut, g.structs, g.pkgs)
}

// GenerateMocks generates mock code for interfaces.
func (g *Generator) GenerateMocks() (map[string][]byte, error) {
	return WriteMocks(g.interfaces, g.pkgs, g.config.ForceTyped, g.config.OutputTemplate)
}

// GenerateApplyFixtures generates the fixture wiring code.
func (g *Generator) GenerateApplyFixtures() (map[string][]byte, error) {
	return WriteApplyFixtures(g.interfaces, g.pkgs, g.config.FixturesFile)
}
