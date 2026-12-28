package processor_ng

import (
	"bytes"
	"fmt"
	"log"
	"path/filepath"
	"strings"
	"text/template"

	"github.com/go-yaaf/yaaf-code-gen/model"
	"github.com/go-yaaf/yaaf-code-gen/processor"
)

// region TS template Classes Processor --------------------------------------------------------------------------------

// Generate classes
func (p *NgProcessor) handleTsClasses(flagEnums map[string]bool) error {
	m := p.Model
	funcMap := template.FuncMap{
		"getTsType":      func(t string) string { return processor.ResolveTsType(t, flagEnums) },
		"addImports":     processor.BuildClassImports,
		"addImports2":    func(c model.ClassInfo) string { return processor.BuildFactoriesImports(m, c) },
		"addConstructor": processor.BuildClassConstructor,
		"join":           strings.Join,
		"genericsParam":  processor.BuildGenericsParam,
		"addNewInstance": func(c model.ClassInfo) string { return processor.BuildNewInstance(m, c) },
	}

	classList := m.ListClasses()

	folder := filepath.Join(p.Output, "model")
	if err := p.EnsureDir(folder); err != nil {
		return err
	}

	tp := processor.GetExternalTemplate("class", classTsTemplate, funcMap)
	tmpl, err := template.New("base_class.ts.tpl").Funcs(tp.FuncMap).Parse(tp.Template)
	if err != nil {
		return fmt.Errorf("parsing class template: %w", err)
	}

	var list []string
	for _, enum := range m.ListEnums() {
		if safeName := processor.SanitizeName(enum.Name); safeName != "" {
			list = append(list, safeName)
		}
	}

	for _, class := range classList {
		// For parameter classes, do not create TS file or export
		if class.IsParam {
			continue
		}

		safeName := processor.SanitizeName(class.Name)
		if safeName == "" {
			log.Printf("skipping class with unsafe name: %q", class.Name)
			continue
		}

		var tpl bytes.Buffer
		if err := tmpl.Execute(&tpl, *class); err != nil {
			return fmt.Errorf("executing class template for %q: %w", class.Name, err)
		}
		processedContent := p.TrimNewLines(tpl.String())

		if _, err := p.WriteConfinedFile(folder, safeName, ".ts", processedContent); err != nil {
			return fmt.Errorf("writing class %q: %w", class.Name, err)
		}
		list = append(list, safeName)
	}

	return p.generateIndexTs(list, folder)
}

// endregion

// region TypeScript class file template -------------------------------------------------------------------------------

var classTsTemplate = `
{{. | addImports}}
{{. | addImports2}}

{{range .Docs}}
// {{.}}{{end}}
export class {{.Name}}{{. | genericsParam }}{{template "extend" .}} {
{{range .Fields}}
	// {{range .Docs}}{{.}} {{end}}
	public {{.Json}}: {{.TsType }}{{ if .IsArray }}[]{{ end }};
{{end}}
{{ if not .IsExtend }}{{. | addConstructor }}{{end}}

{{ if eq .Name "BaseEntityEx" }}

{{end}}
}



// New empty instance
{{. | addNewInstance}}


{{define "extend"}}{{ if .IsExtend }} extends {{.BaseClass}}{{ end }}{{end}}


{{define "getColumnDef"}}
export function Get{{.Name}}ColumnsDef() : ColumnDef[] {
    let result : ColumnDef[] = [];
	result.push(new ColumnDef("", "id", "string", ""));
	result.push(new ColumnDef("", "createdOn", "number", "datetime"));
	result.push(new ColumnDef("", "updatedOn", "number", "datetime"));
	{{range .Fields}}result.push(new ColumnDef("", "{{.Json}}", "{{.TsType}}", "{{.Format}}"));
	{{end}}

	return result;
}
{{end}}

`

// endregion
