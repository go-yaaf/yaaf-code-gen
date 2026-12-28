package parser

import (
	"fmt"
	"go/ast"
	"reflect"
	"strconv"
	"strings"

	"github.com/go-yaaf/yaaf-code-gen/model"
)

// processEnumType processes an @Enum type declaration.
func (p *FileParser) processEnumType(ti *model.TypeInfo, spec *ast.TypeSpec) error {
	if spec == nil {
		return fmt.Errorf("nil type spec")
	}

	ei := model.NewEnumInfo(ti.Name)
	ei.TsName = ti.TsName
	ei.PackageFullName = ti.PackageFullName
	ei.PackageShortName = ti.PackageShortName
	ei.Docs = ti.Docs
	ei.TableName = ti.TableName

	if ident, ok := spec.Type.(*ast.Ident); ok {
		ei.Type = ident.Name
	}

	// Attach any enum values parsed before this enum declaration.
	if pending, ok := p.pendingEnumValues[ei.Name]; ok {
		for _, val := range pending {
			ei.AddValue(val)
		}
		delete(p.pendingEnumValues, ei.Name)
	}

	// Add enum to package
	p.Model.AddEnumInfo(ei)
	return nil
}

// processEnumValues processes an @EnumValuesFor struct declaration.
func (p *FileParser) processEnumValues(ti *model.TypeInfo, spec *ast.TypeSpec) error {
	if spec == nil {
		return fmt.Errorf("nil type spec")
	}
	structType, ok := spec.Type.(*ast.StructType)
	if !ok {
		return fmt.Errorf("enum values spec %s must be a struct, got %T", spec.Name.Name, spec.Type)
	}
	if structType.Fields == nil {
		return nil
	}

	enm := p.Model.GetEnum(ti.TableName)
	for _, fld := range structType.Fields.List {
		if len(fld.Names) == 0 || fld.Tag == nil {
			continue
		}
		ev := model.NewEnumValueInfo(fld.Names[0].Name)
		p.processEnumValueComments(ev, fld.Doc, fld.Comment)
		if err := p.processEnumValueTags(ev, fld.Tag.Value); err != nil {
			continue
		}
		if enm != nil {
			enm.AddValue(ev)
		} else {
			p.pendingEnumValues[ti.TableName] = append(p.pendingEnumValues[ti.TableName], ev)
		}
	}
	return nil
}

// Extract documentation comments for an enum value.
func (p *FileParser) processEnumValueComments(evi *model.EnumValueInfo, groups ...*ast.CommentGroup) {
	for _, group := range groups {
		if group == nil {
			continue
		}
		for _, comment := range group.List {
			if doc := p.trimComment(comment.Text); len(doc) > 0 {
				evi.Docs = append(evi.Docs, doc)
			}
		}
	}
}

// Extract numeric value from struct tag (e.g. `value:"1"` or `value:"1" label:"Active"`).
func (p *FileParser) processEnumValueTags(evi *model.EnumValueInfo, tag string) error {
	raw := strings.TrimSpace(strings.Trim(tag, "`"))
	if valStr := reflect.StructTag(raw).Get("value"); valStr != "" {
		num, err := strconv.Atoi(strings.TrimSpace(valStr))
		if err != nil {
			return fmt.Errorf("enum value tag %q is not a valid integer: %w", valStr, err)
		}
		evi.Value = num
		return nil
	}

	// Fallback for unquoted tags like `value:1`.
	idx := strings.Index(raw, "value:")
	if idx == -1 {
		return fmt.Errorf("enum value tag has no value")
	}
	rest := strings.TrimSpace(raw[idx+len("value:"):])
	if space := strings.IndexAny(rest, " \t"); space >= 0 {
		rest = rest[:space]
	}
	rest = strings.Trim(rest, `"`)
	num, err := strconv.Atoi(rest)
	if err != nil {
		return fmt.Errorf("enum value tag has no valid value: %w", err)
	}
	evi.Value = num
	return nil
}
