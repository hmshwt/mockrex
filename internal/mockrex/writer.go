package mockrex

import (
	_ "embed"
)

//go:embed templates/builders.tmpl
var buildersTemplate string

//go:embed templates/mock.tmpl
var mockTemplate string

//go:embed templates/universal_mock.tmpl
var universalMockTemplate string

//go:embed templates/apply_fixtures.tmpl
var applyFixturesTemplate string
