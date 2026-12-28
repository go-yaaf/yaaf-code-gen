package processor_ng

import (
	"bytes"
	"fmt"
	"log"
	"path/filepath"
	"text/template"

	"github.com/go-yaaf/yaaf-code-gen/processor"
)

// region TS template Enums Processor ----------------------------------------------------------------------------------

// Generate enums and return the sanitized names written.
func (p *NgProcessor) handleTsEnums() ([]string, error) {
	funcMap := template.FuncMap{
		"toDisplayName": processor.ToDisplayName,
	}

	enumList := p.Model.ListEnums()

	folder := filepath.Join(p.Output, "model")
	if err := p.EnsureDir(folder); err != nil {
		return nil, err
	}

	tp := processor.GetExternalTemplate("enum", enumTsTemplate, funcMap)
	tmpl, err := template.New("base_enum.ts.tpl").Funcs(tp.FuncMap).Parse(tp.Template)
	if err != nil {
		return nil, fmt.Errorf("parsing enum template: %w", err)
	}

	var list []string
	for _, enum := range enumList {
		safeName := processor.SanitizeName(enum.Name)
		if safeName == "" {
			log.Printf("skipping enum with unsafe name: %q", enum.Name)
			continue
		}

		var tpl bytes.Buffer
		if err := tmpl.Execute(&tpl, *enum); err != nil {
			return nil, fmt.Errorf("executing enum template for %q: %w", enum.Name, err)
		}

		if _, err := p.WriteConfinedFile(folder, safeName, ".ts", tpl.String()); err != nil {
			return nil, fmt.Errorf("writing enum %q: %w", enum.Name, err)
		}
		list = append(list, safeName)
	}

	return list, nil
}

// endregion

// region TypeScript enum file template -------------------------------------------------------------------------------

var enumTsTemplate = `
import { Tuple } from '.';

{{range .Docs}}
// {{.}}{{end}}
export enum {{.Name}} {
{{range .Values}}
    // {{range .Docs}}{{.}} {{end}}
    {{.Name}} = {{.Value}},
{{end}}
}

// Return list of {{.Name}} values and their display names
export function Get{{.Name}}s() : Tuple<{{.Name}}, string>[] {
	let result : Tuple<{{.Name}}, string>[] = [];
    {{range .Values}}{{ if ne .Name "UNDEFINED" }}result.push(new Tuple<{{$.Name}}, string>({{$.Name}}.{{.Name}}, '{{$.Name}}.{{.Name}}')){{ end }}
	{{end}}
    return result;
}

// Return map of {{.Name}} values and their display names
export function Map{{.Name}}s() : Map<{{.Name}}, string> {
    let result = new Map<{{.Name}}, string>();
    {{range .Values}}result.set({{$.Name}}.{{.Name}}, '{{.Name | toDisplayName}}');
	{{end}}
    return result;
}
`

// endregion
