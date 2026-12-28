package parser

import (
	"fmt"
	"go/ast"

	"github.com/go-yaaf/yaaf-code-gen/model"
)

// processEntityType processes an @Entity struct declaration.
func (p *FileParser) processEntityType(ti *model.TypeInfo, spec *ast.TypeSpec) error {
	return p.processStructType(ti, spec, "Entities")
}

// processDataType processes a @Data struct declaration.
func (p *FileParser) processDataType(ti *model.TypeInfo, spec *ast.TypeSpec) error {
	return p.processStructType(ti, spec, "Data Types")
}

func (p *FileParser) processStructType(ti *model.TypeInfo, spec *ast.TypeSpec, defaultGroup string) error {
	if spec == nil {
		return fmt.Errorf("nil type spec")
	}

	ci := model.NewClassInfo(ti.Name)
	ci.TsName = ti.TsName
	ci.PackageFullName = ti.PackageFullName
	ci.PackageShortName = ti.PackageShortName
	ci.Docs = ti.Docs
	ci.TableName = ti.TableName

	if len(ti.Group) == 0 {
		ci.Group = defaultGroup
	} else {
		ci.Group = ti.Group
	}

	if spec.TypeParams != nil {
		p.processClassGenericsParams(ci, spec.TypeParams)
	}

	// Add field elements to class
	if structType, ok := spec.Type.(*ast.StructType); ok && structType.Fields != nil {
		for _, field := range structType.Fields.List {
			ci.Fields = append(ci.Fields, p.processClassField(field, ci)...)
		}
	}

	// Add class to model
	p.Model.AddClassInfo(ci)
	return nil
}

// Process class generics type arguments
func (p *FileParser) processClassGenericsParams(ci *model.ClassInfo, params *ast.FieldList) {
	if params == nil || params.List == nil {
		return
	}
	ci.IsGeneric = true
	for _, field := range params.List {
		constraint := "any"
		switch ft := field.Type.(type) {
		case *ast.Ident:
			constraint = ft.Name
		case *ast.SelectorExpr:
			constraint = ft.Sel.Name
		case *ast.InterfaceType:
			constraint = "any"
		}
		for _, fn := range field.Names {
			ci.GenericTypes = append(ci.GenericTypes, model.StringKeyValue{Key: fn.Name, Value: constraint})
		}
	}
}

// processAliasType processes an @Alias type declaration.
func (p *FileParser) processAliasType(ti *model.TypeInfo, spec *ast.TypeSpec) error {
	if spec == nil {
		return fmt.Errorf("nil type spec")
	}
	p.Model.AddAlias(ti.PackageFullName, ti.Name, ti.Alias)
	return nil
}
