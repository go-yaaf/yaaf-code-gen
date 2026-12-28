package generator

import (
	"fmt"
	"strings"
	"text/template"

	"github.com/go-yaaf/yaaf-code-gen/model"
	"github.com/go-yaaf/yaaf-code-gen/processor"
	"github.com/go-yaaf/yaaf-code-gen/processor_ng"
	"github.com/go-yaaf/yaaf-code-gen/processor_ts"
)

// CodeGenerator is the main tool to parse source folder
type CodeGenerator struct {
	sourceFolders  map[string]string // Map of source folders to namespaces
	targetFolder   string            // Root target folder for the artifacts
	targetPlatform string            // Use target platform (default is: Angular)
	pathFilters    []string          // Filter to process only files that their path includes the filter
	Model          *model.MetaModel  // The generated abstract model
}

func NewCodeGenerator() *CodeGenerator {
	return &CodeGenerator{
		Model:          model.NewMetaModel(),
		sourceFolders:  make(map[string]string),
		pathFilters:    make([]string, 0),
		targetPlatform: "angular",
	}
}

// WithSourceFolder adds new Go source folder with pkg name
func (cg *CodeGenerator) WithSourceFolder(path string, pkg string) *CodeGenerator {
	cg.sourceFolders[path] = pkg
	return cg
}

// WithTargetFolder sets the target artifacts folders
func (cg *CodeGenerator) WithTargetFolder(path string) *CodeGenerator {
	cg.targetFolder = path
	return cg
}

// WithPathFilter add a filter to process only files that their path includes the filter
func (cg *CodeGenerator) WithPathFilter(filter string) *CodeGenerator {
	cg.pathFilters = append(cg.pathFilters, filter)
	return cg
}

// WithEnumTemplate sets the enum template and map of functions
func (cg *CodeGenerator) WithEnumTemplate(template string, funcMap template.FuncMap) *CodeGenerator {
	processor.AddExternalTemplate("enum", template, funcMap)
	return cg
}

// WithClassTemplate sets the class template and map of functions
func (cg *CodeGenerator) WithClassTemplate(template string, funcMap template.FuncMap) *CodeGenerator {
	processor.AddExternalTemplate("class", template, funcMap)
	return cg
}

// WithServiceTemplate sets the service template and map of functions
func (cg *CodeGenerator) WithServiceTemplate(template string, funcMap template.FuncMap) *CodeGenerator {
	processor.AddExternalTemplate("service", template, funcMap)
	return cg
}

// WithTargetPlatform set the target platform
func (cg *CodeGenerator) WithTargetPlatform(platform string) *CodeGenerator {
	cg.targetPlatform = platform
	return cg
}

// Process the source folders and generate artifacts
func (cg *CodeGenerator) Process() error {
	if err := parseFolders(cg.Model, cg.sourceFolders, cg.pathFilters); err != nil {
		return fmt.Errorf("failed to parse source files: %w", err)
	}

	cg.Model.ReplaceAliases()
	cg.Model.FillDependencies()

	return cg.createSourceFiles()
}

// Create TypeScript files
func (cg *CodeGenerator) createSourceFiles() error {
	platform := strings.ToLower(strings.TrimSpace(cg.targetPlatform))

	switch platform {
	case "axios":
		p := processor_ts.NewTsProcessor(cg.Model, cg.targetFolder)
		return p.Start()
	case "angular":
		p := processor_ng.NewTsProcessor(cg.Model, cg.targetFolder)
		return p.Start()
	default:
		return fmt.Errorf("invalid platform: %s (supported platforms: angular, axios)", platform)
	}
}
