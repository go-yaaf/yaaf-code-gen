package parser

import (
	"fmt"
	"go/ast"
	"go/build"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strings"

	"github.com/go-yaaf/yaaf-code-gen/model"
)

// FileParser is used to parse go file and extract the meta model
type FileParser struct {
	Model             *model.MetaModel
	ClassMap          map[string]*model.ClassInfo
	pathFilters       []string // Filter to process only files that their path includes the filters list
	parsedFiles       map[string]bool
	pendingEnumValues map[string][]*model.EnumValueInfo
	pendingMethods    map[string][]*model.MethodInfo
}

func NewFileParser(m *model.MetaModel, filters []string) *FileParser {
	return &FileParser{
		Model:             m,
		pathFilters:       filters,
		parsedFiles:       make(map[string]bool),
		pendingEnumValues: make(map[string][]*model.EnumValueInfo),
		pendingMethods:    make(map[string][]*model.MethodInfo),
	}
}

// region General Methods ----------------------------------------------------------------------------------------------

// ParseFile parse go file
func (p *FileParser) ParseFile(filePath string) error {
	cleanPath := filepath.Clean(filePath)
	if p.parsedFiles[cleanPath] {
		return nil
	}

	fSet := token.NewFileSet()
	result, err := parser.ParseFile(fSet, cleanPath, nil, parser.ParseComments)
	if err != nil {
		return err
	}
	p.parsedFiles[cleanPath] = true

	for _, imp := range result.Imports {
		if imPath := p.getAbsolutePath(imp.Path.Value); imPath != "" {
			p.ParseFolder(imPath)
		}
	}

	for _, dcl := range result.Decls {
		switch spec := dcl.(type) {
		case *ast.GenDecl:
			_ = p.processType(result.Name.Name, spec)
		case *ast.FuncDecl:
			_ = p.processServiceMethod(spec)
		}
	}
	return nil
}

func (p *FileParser) ParseFolder(folderPath string) {
	if folderPath == "" {
		return
	}
	files, err := os.ReadDir(folderPath)
	if err != nil {
		return
	}
	for _, fe := range files {
		if fe.IsDir() {
			continue
		}
		filePath := filepath.Join(folderPath, fe.Name())
		if filepath.Ext(filePath) == ".go" {
			if p.checkFilter(filePath) {
				_ = p.ParseFile(filePath)
			}
		}
	}
}

// Get absolute path from import path
func (p *FileParser) getAbsolutePath(relPath string) string {
	relPath = strings.Trim(relPath, `"`)
	if relPath == "" {
		return ""
	}
	gp := os.Getenv("GOPATH")
	if gp == "" {
		gp = build.Default.GOPATH
	}
	if gp == "" {
		return ""
	}
	return filepath.Join(gp, "src", relPath)
}

func (p *FileParser) checkFilter(filePath string) bool {
	if len(p.pathFilters) == 0 {
		return true
	}

	normalized := filepath.ToSlash(filePath)

	// Check the filters
	for _, filter := range p.pathFilters {
		if strings.Contains(normalized, filter) {
			return true
		}
	}

	// Check yaaf-common
	if strings.Contains(normalized, "/yaaf-common/") {
		return true
	}

	// Check yaaf-common-net
	if strings.Contains(normalized, "/yaaf-common-net/") {
		return true
	}

	return false
}

// processType processes all TypeSpecs within a GenDecl (supporting grouped type (...) blocks).
func (p *FileParser) processType(pkgName string, decl *ast.GenDecl) error {
	if len(decl.Specs) < 1 {
		return fmt.Errorf("no specs found")
	}

	var firstErr error
	for _, rawSpec := range decl.Specs {
		spec, ok := rawSpec.(*ast.TypeSpec)
		if !ok {
			continue
		}

		ti := model.NewTypeInfo(spec.Name.Name)
		ti.PackageFullName = "model"
		ti.PackageShortName = "model"

		// For a single-spec declaration, Go attaches the doc comment to decl.Doc.
		// For a grouped type (...) block, each spec has its own spec.Doc.
		var groups []*ast.CommentGroup
		if len(decl.Specs) == 1 && decl.Doc != nil {
			groups = append(groups, decl.Doc)
		}
		if spec.Doc != nil {
			groups = append(groups, spec.Doc)
		}
		if spec.Comment != nil {
			groups = append(groups, spec.Comment)
		}

		p.processTypeComments(ti, groups...)
		var err error
		switch ti.Type {
		case "@Entity":
			err = p.processEntityType(ti, spec)
		case "@Data":
			err = p.processDataType(ti, spec)
		case "@Alias":
			err = p.processAliasType(ti, spec)
		case "@Enum":
			err = p.processEnumType(ti, spec)
		case "@EnumValues":
			err = p.processEnumValues(ti, spec)
		case "@Service":
			err = p.processServiceType(ti, spec)
		default:
			continue
		}
		if err != nil && firstErr == nil {
			firstErr = err
		}
	}
	return firstErr
}

// Process class comments
func (p *FileParser) processTypeComments(ti *model.TypeInfo, groups ...*ast.CommentGroup) {
	// process comments
	for _, group := range groups {
		if group == nil {
			continue
		}
		for _, comment := range group.List {
			line := p.trimComment(comment.Text)
			if len(line) == 0 {
				continue
			}

			if strings.HasPrefix(line, "@Entity:") {
				ti.TableName = p.getTagValue(line, "@Entity:")
				ti.Type = "@Entity"
			} else if strings.HasPrefix(line, "@Data") {
				ti.Type = "@Data"
			} else if strings.HasPrefix(line, "@Alias:") {
				ti.Alias = p.getTagValue(line, "@Alias:")
				ti.Type = "@Alias"
			} else if strings.HasPrefix(line, "@Alias") {
				ti.Type = "@Alias"
			} else if strings.HasPrefix(line, "@EnumValuesFor:") {
				ti.TableName = p.getTagValue(line, "@EnumValuesFor:")
				ti.Type = "@EnumValues"
			} else if strings.HasPrefix(line, "@Enum") {
				ti.Type = "@Enum"
			} else if strings.HasPrefix(line, "@Service:") {
				altName := p.getTagValue(line, "@Service:")
				if altName != "" {
					ti.TsName = altName
				} else {
					ti.TsName = model.Title(ti.TsName)
				}
				ti.Type = "@Service"
			} else if strings.HasPrefix(line, "@Service") {
				ti.TsName = model.Title(ti.TsName)
				ti.Type = "@Service"
			} else if strings.HasPrefix(line, "@Path:") {
				ti.Path = p.getTagValue(line, "@Path:")
			} else if strings.HasPrefix(line, "@RequestHeader:") {
				ti.AddHeader(p.getTagValue(line, "@RequestHeader:"))
			} else if strings.HasPrefix(line, "@Context:") {
				ti.Context = p.getTagValue(line, "@Context:")
			} else if strings.HasPrefix(line, "@ResourceGroup:") {
				ti.Group = p.getTagValue(line, "@ResourceGroup:")
			} else {
				ti.Docs = append(ti.Docs, line)
			}
		}
	}
}

// region Internal helpers for proto processing ------------------------------------------------------------------------

// Trim comments
func (p *FileParser) trimComment(line string) string {
	trimmed := strings.TrimSpace(line)

	if strings.HasPrefix(trimmed, "/*") {
		trimmed = strings.TrimSpace(strings.TrimPrefix(trimmed, "/*"))
	}
	if strings.HasSuffix(trimmed, "*/") {
		trimmed = strings.TrimSpace(strings.TrimSuffix(trimmed, "*/"))
	}
	if strings.HasPrefix(trimmed, "*") {
		trimmed = strings.TrimSpace(strings.TrimPrefix(trimmed, "*"))
	}
	if strings.HasPrefix(trimmed, "//") {
		trimmed = strings.TrimSpace(strings.TrimPrefix(trimmed, "//"))
	}
	return trimmed
}

// Get simple name (not canonical name)
func (p *FileParser) getSimpleName(name string) string {
	idx := strings.LastIndex(name, ".")
	if idx > 0 {
		return name[idx+1:]
	}
	return name
}

// Extract tag value from comment with tag
func (p *FileParser) getTagValue(line string, tag string) string {
	return strings.TrimSpace(strings.TrimPrefix(line, tag))
}

// endregion
