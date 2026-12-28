package parser

import (
	"fmt"
	"go/ast"
	"reflect"
	"strings"

	"github.com/go-yaaf/yaaf-code-gen/model"
)

// Process class field(s). A single ast.Field can declare multiple names (e.g. `A, B string`).
func (p *FileParser) processClassField(field *ast.Field, ci *model.ClassInfo) []*model.FieldInfo {
	// Field has no name, it is an embedded/inherited class
	if len(field.Names) < 1 {
		p.processInheritedClass(field, ci)
		return nil
	}

	result := make([]*model.FieldInfo, 0, len(field.Names))
	for _, ident := range field.Names {
		fi := &model.FieldInfo{
			Name:     ident.Name,
			FullName: fmt.Sprintf("%s.%s", ci.Name, ident.Name),
			TsName:   model.SmallCaps(ident.Name),
			Json:     model.SmallCaps(ident.Name),
			Docs:     make([]string, 0),
		}

		p.processFieldType(fi, field.Type)

		if field.Tag != nil {
			p.processFieldTag(fi, ci, field.Tag.Value)
		}

		ignoreField := false
		// Process inline comments
		if field.Comment != nil {
			if !p.processFieldComments(fi, ci, field.Comment.List) {
				ignoreField = true
			}
		}

		// Process upper documentation
		if field.Doc != nil {
			if !p.processFieldComments(fi, ci, field.Doc.List) {
				ignoreField = true
			}
		}

		if !ignoreField {
			result = append(result, fi)
		}
	}
	return result
}

// processFieldType populates fi's Type, TsType, Format, IsArray, IsComplex, and GenericTypes from an AST expression.
func (p *FileParser) processFieldType(fi *model.FieldInfo, expr ast.Expr) {
	switch ft := expr.(type) {
	case *ast.Ident:
		p.processFieldTypeIdent(fi, ft)
	case *ast.SelectorExpr:
		p.processFieldTypeIdent(fi, ft.Sel)
	case *ast.StarExpr:
		p.processFieldType(fi, ft.X)
	case *ast.ArrayType:
		p.processFieldTypeArray(fi, ft)
	case *ast.MapType:
		p.processFieldTypeMap(fi, ft)
	case *ast.IndexExpr:
		p.processFieldTypeGeneric(fi, ft)
	case *ast.IndexListExpr:
		p.processFieldTypeGenerics(fi, ft)
	case *ast.InterfaceType:
		fi.Type = "any"
		fi.TsType = "any"
		fi.IsComplex = true
	default:
		fi.Type = "any"
		fi.TsType = "any"
		fi.IsComplex = true
	}
}

// If class has field with no name, it is inherited class
func (p *FileParser) processInheritedClass(field *ast.Field, ci *model.ClassInfo) {
	ci.IsExtend = true

	ft := field.Type
	if star, ok := ft.(*ast.StarExpr); ok {
		ft = star.X
	}
	switch t := ft.(type) {
	case *ast.Ident:
		ci.BaseClass = t.Name
	case *ast.SelectorExpr:
		ci.BaseClass = t.Sel.Name
	}
}

// Process field comments and extract tags to enrich class and field metadata.
// Returns false when the field itself should be excluded (e.g. @InheritFrom).
func (p *FileParser) processFieldComments(fi *model.FieldInfo, ci *model.ClassInfo, comments []*ast.Comment) bool {
	for _, comment := range comments {
		line := p.trimComment(comment.Text)
		if len(line) == 0 {
			continue
		}

		if strings.HasPrefix(line, "@InheritFrom") {
			ci.BaseClass = fi.Type
			ci.IsExtend = true
			return false
		} else if strings.HasPrefix(line, "@Json:") {
			fi.Json = p.getTagValue(line, "@Json:")
		} else if strings.HasPrefix(line, "@Type:") {
			fi.TsType = p.getTagValue(line, "@Type:")
		} else if strings.HasPrefix(line, "@Alias:") {
			fi.Alias = p.getTagValue(line, "@Alias:")
		} else if strings.HasPrefix(line, "@Format:") {
			fi.Format = p.getTagValue(line, "@Format:")
		} else if strings.HasPrefix(line, "@PathParam") {
			fi.ParamType = "path"
		} else if strings.HasPrefix(line, "@QueryParam") {
			fi.ParamType = "query"
		} else if strings.HasPrefix(line, "@BodyParam") {
			fi.ParamType = "body"
		} else if strings.HasPrefix(line, "@FileParam") {
			fi.ParamType = "file"
		} else {
			fi.Docs = append(fi.Docs, line)
		}
	}

	return true
}

// Process Go struct tags (e.g. `json:"user_id,omitempty" db:"user_id"`).
func (p *FileParser) processFieldTag(fi *model.FieldInfo, ci *model.ClassInfo, tag string) {
	raw := strings.TrimSpace(strings.Trim(tag, "`"))
	jsonTag := reflect.StructTag(raw).Get("json")
	if jsonTag == "" {
		return
	}
	name, _, _ := strings.Cut(jsonTag, ",")
	name = strings.TrimSpace(name)
	if name != "" && name != "-" {
		fi.Json = name
	}
}

// process simple type
func (p *FileParser) processFieldTypeIdent(fi *model.FieldInfo, ft *ast.Ident) {
	fi.Type = ft.Name
	fi.TsType = model.GetTsType(ft.Name)

	// Set default format
	switch fi.Type {
	case "double", "float", "float32", "float64":
		fi.Format = "decimal"
	case "Timestamp":
		fi.Format = "datetime"
	}
	fi.IsComplex = !(fi.TsType == "number" || fi.TsType == "string" || fi.TsType == "boolean")
}

// process array type
func (p *FileParser) processFieldTypeArray(fi *model.FieldInfo, arrType *ast.ArrayType) {
	fi.IsArray = true
	p.processFieldType(fi, arrType.Elt)
	fi.IsArray = true
}

// process map type
func (p *FileParser) processFieldTypeMap(fi *model.FieldInfo, mapType *ast.MapType) {
	fi.Type = "Json"
	fi.TsType = model.GetTsType(fi.Type)
	fi.IsComplex = true
}

func exprBaseName(expr ast.Expr) string {
	switch t := expr.(type) {
	case *ast.Ident:
		return t.Name
	case *ast.SelectorExpr:
		return t.Sel.Name
	case *ast.StarExpr:
		return exprBaseName(t.X)
	case *ast.InterfaceType:
		return "any"
	default:
		return ""
	}
}

// formatGenericExpr returns canonical Go-style and TS-style strings for a type expression inside generics.
func (p *FileParser) formatGenericExpr(fi *model.FieldInfo, expr ast.Expr) (canon string, ts string) {
	switch t := expr.(type) {
	case *ast.Ident:
		p.addFieldGenericTypes(fi, "", t.Name)
		return t.Name, model.GetTsType(t.Name)
	case *ast.SelectorExpr:
		p.addFieldGenericTypes(fi, "", t.Sel.Name)
		return t.Sel.Name, model.GetTsType(t.Sel.Name)
	case *ast.StarExpr:
		return p.formatGenericExpr(fi, t.X)
	case *ast.ArrayType:
		c, tsInner := p.formatGenericExpr(fi, t.Elt)
		return "[]" + c, tsInner + "[]"
	case *ast.InterfaceType:
		return "any", "any"
	case *ast.MapType:
		return "Json", model.GetTsType("Json")
	case *ast.IndexExpr:
		xName := exprBaseName(t.X)
		if xName == "" {
			return "any", "any"
		}
		p.addFieldGenericTypes(fi, xName, xName)
		cArg, tsArg := p.formatGenericExpr(fi, t.Index)
		return fmt.Sprintf("%s[%s]", xName, cArg), fmt.Sprintf("%s<%s>", model.GetTsType(xName), tsArg)
	case *ast.IndexListExpr:
		xName := exprBaseName(t.X)
		if xName == "" {
			return "any", "any"
		}
		p.addFieldGenericTypes(fi, xName, xName)
		cArgs := make([]string, 0, len(t.Indices))
		tsArgs := make([]string, 0, len(t.Indices))
		for _, ind := range t.Indices {
			cArg, tsArg := p.formatGenericExpr(fi, ind)
			cArgs = append(cArgs, cArg)
			tsArgs = append(tsArgs, tsArg)
		}
		return fmt.Sprintf("%s[%s]", xName, strings.Join(cArgs, ", ")), fmt.Sprintf("%s<%s>", model.GetTsType(xName), strings.Join(tsArgs, ", "))
	default:
		return "any", "any"
	}
}

// process generic type in the form of X[ind]
func (p *FileParser) processFieldTypeGeneric(fi *model.FieldInfo, genType *ast.IndexExpr) {
	xName := exprBaseName(genType.X)
	if xName == "" {
		fi.Type = "any"
		fi.TsType = "any"
		fi.IsComplex = true
		return
	}

	idxCanon, idxTs := p.formatGenericExpr(fi, genType.Index)
	tsName := model.GetTsType(xName)

	fi.Type = fmt.Sprintf("%s[%s]", xName, idxCanon)
	fi.TsType = fmt.Sprintf("%s<%s>", tsName, idxTs)
	fi.IsGeneric = true
	fi.IsComplex = true
}

// process generic type in the form of X[ind1, ind2, ...]
func (p *FileParser) processFieldTypeGenerics(fi *model.FieldInfo, genTypes *ast.IndexListExpr) {
	xName := exprBaseName(genTypes.X)
	if xName == "" {
		fi.Type = "any"
		fi.TsType = "any"
		fi.IsComplex = true
		return
	}

	idxNames := make([]string, 0, len(genTypes.Indices))
	tsIndexes := make([]string, 0, len(genTypes.Indices))
	for _, ind := range genTypes.Indices {
		cArg, tsArg := p.formatGenericExpr(fi, ind)
		idxNames = append(idxNames, cArg)
		tsIndexes = append(tsIndexes, tsArg)
	}

	tsName := model.GetTsType(xName)
	fi.Type = fmt.Sprintf("%s[%s]", xName, strings.Join(idxNames, ", "))
	fi.TsType = fmt.Sprintf("%s<%s>", tsName, strings.Join(tsIndexes, ", "))
	fi.IsGeneric = true
	fi.IsComplex = true
}

// Add only complex type to generics list, ignore primitive types
func (p *FileParser) addFieldGenericTypes(fi *model.FieldInfo, name, idxType string) {
	if model.IsPrimitiveType(idxType) {
		return
	}
	fi.GenericTypes = append(fi.GenericTypes, model.StringKeyValue{Key: name, Value: idxType})
}
