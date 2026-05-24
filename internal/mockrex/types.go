package mockrex

// InterfaceInfo holds information about a discovered interface.
type InterfaceInfo struct {
	PackagePath   string
	PackageName   string
	PackageDir    string
	Name          string
	Methods       []MethodInfo
	HasUnexported bool     // true if any method uses unexported types
	Imports       []string // import paths needed for this interface
}

// MethodInfo holds information about a method.
type MethodInfo struct {
	Name            string
	QualifiedName   string // "Interface.Method"
	Params          []ParamInfo
	Results         []ParamInfo
	ReturnTypes     []string // Type expressions of results
	BuilderCategory string   // populated if first return is a known fixture type
	HasErrorReturn  bool
	IsVoid          bool
	Signature       string
	IsVariadic      bool
}

// ParamInfo holds information about a parameter or return value.
type ParamInfo struct {
	Name       string
	TypeExpr   string
	IsVariadic bool
}

// StructInfo holds information about a discovered struct.
type StructInfo struct {
	PackagePath string
	PackageName string
	PackageDir  string
	Name        string
	Fields      []FieldInfo
}

// FieldInfo holds information about a struct field.
type FieldInfo struct {
	Name     string  // e.g. "ID", "Name"
	TypeExpr string  // e.g. "string", "bool", "int"
	YAMLKey  string  // snake_case version, e.g. "id", "name"
}

// Analyzer holds the configuration for the analysis pass.
type Analyzer struct {
	Config *Config
}

// MockTemplateData contains data for generating mock templates.
type MockTemplateData struct {
	PackageName string
	Interfaces  []InterfaceTemplateData
	Imports     []string
}

// InterfaceTemplateData contains information about a single interface for templates.
type InterfaceTemplateData struct {
	Name          string
	Methods       []TemplateMethodInfo
	HasUnexported bool
}

// TemplateMethodInfo contains method information for templates.
type TemplateMethodInfo struct {
	Name            string
	Params          []TemplateParamInfo
	Results         []TemplateParamInfo
	IsVariadic      bool
	BuilderCategory string // populated if first return is a known fixture type
	HasErrorReturn  bool
	HasUnexported   bool // true if parent interface has unexported types
}

// TemplateParamInfo contains parameter information for templates.
type TemplateParamInfo struct {
	Name       string
	TypeExpr   string
	IsVariadic bool
}