package processor_ts

import (
	"bytes"
	"fmt"
	"log"
	"path/filepath"
	"sort"
	"strings"
	"text/template"

	"github.com/go-yaaf/yaaf-code-gen/model"
	"github.com/go-yaaf/yaaf-code-gen/processor"
)

// region TS template Service Processor --------------------------------------------------------------------------------

// Generate all services
func (p *TsProcessor) handleTsServices(flagEnums map[string]bool) error {
	serviceList := p.Model.ListServices()

	funcMap := template.FuncMap{
		"toLowerCase":        strings.ToLower,
		"toCamelCase":        processor.ToCamelCase,
		"escapeSingleQuote":  processor.EscapeTsSingleQuote,
		"methodContent":      processor.BuildMethodContent,
		"handleMethodParams": func(mi model.MethodInfo) string { return processor.BuildMethodParams(mi, flagEnums) },
		"addServiceImports":  processor.BuildServiceImports,
	}

	folder := filepath.Join(p.Output, "services")
	if err := p.EnsureDir(folder); err != nil {
		return err
	}

	tp := processor.GetExternalTemplate("service", serviceTsTemplate, funcMap)
	tmpl, err := template.New("base_service.ts.tpl").Funcs(tp.FuncMap).Parse(tp.Template)
	if err != nil {
		return fmt.Errorf("parsing service template: %w", err)
	}

	var list []string
	for _, service := range serviceList {
		fName := service.Name
		if len(service.TsName) > 0 {
			fName = service.TsName
		}

		// fName may derive from the free-text @Service annotation; confine it to
		// a safe, in-folder file name to prevent path traversal.
		safeName := processor.SanitizeName(fName)
		if safeName == "" {
			log.Printf("skipping service with unsafe name: %q", fName)
			continue
		}

		var tpl bytes.Buffer
		if err := tmpl.Execute(&tpl, *service); err != nil {
			return fmt.Errorf("executing service template for %q: %w", fName, err)
		}
		processedContent := p.TrimNewLines(tpl.String())

		if _, err := p.WriteConfinedFile(folder, safeName, ".ts", processedContent); err != nil {
			return fmt.Errorf("writing service %q: %w", fName, err)
		}
		list = append(list, safeName)
	}

	return p.generateIndexTs(list, folder)
}

// Generate service exports
func (p *TsProcessor) generateServicesExports() error {
	var content []string
	for _, srv := range p.Model.ListServices() {
		content = append(content, srv.Name)
	}
	if len(content) == 0 {
		return nil
	}
	sort.Strings(content)

	tmpl, err := template.New("services.index.ts.tpl").Parse(servicesIndexTsTemplate)
	if err != nil {
		return fmt.Errorf("parsing services.index.ts template: %w", err)
	}

	var tpl bytes.Buffer
	if err := tmpl.Execute(&tpl, content); err != nil {
		return fmt.Errorf("executing services.index.ts template: %w", err)
	}

	fileName, err := processor.ConfinedJoin(p.Output, "services.export.ts")
	if err != nil {
		return err
	}
	return p.WriteFileChecked(fileName, p.TrimNewLines(tpl.String()))
}

// endregion

// region TypeScript service file template -----------------------------------------------------------------------------

var serviceTsTemplate = `
import { RestUtils } from '../../rest-utils';

{{. | addServiceImports}}

{{range .Docs}}
// {{.}} {{end}}
export class {{.TsName}} {

  // URL to web api
  private baseUrl = '{{.Path | escapeSingleQuote}}';

  // Class constructor
  constructor(private apiUrl: string, private rest: RestUtils) {
    this.baseUrl = apiUrl + this.baseUrl;
  }

{{range .Methods}}
  /**{{range .Docs}}
   * {{.}}{{end}}
   */
  {{.Name | toCamelCase}}({{. | handleMethodParams}}) {
    {{. | methodContent}}
  }
{{end}}
}
`

// endregion

// region TypeScript index file template -------------------------------------------------------------------------------

var servicesIndexTsTemplate = `
{{range .}}import { {{.}} } from '.';
{{end}}
export const Services = [
    {{range .}}{{.}},
    {{end}}
]
`

// endregion

// region TypeScript client entry point file template ------------------------------------------------------------------

// Generate client entry point
func (p *TsProcessor) generateClientEntryPoint() error {
	var content []string
	for _, v := range p.Model.ListServices() {
		if processor.SanitizeName(v.TsName) != "" {
			content = append(content, v.TsName)
		}
	}
	if len(content) == 0 {
		return nil
	}
	sort.Strings(content)

	tmpl, err := template.New("pulse.client.ts.tpl").Parse(clientTsTemplate)
	if err != nil {
		return fmt.Errorf("parsing pulse-client.ts template: %w", err)
	}

	var tpl bytes.Buffer
	if err := tmpl.Execute(&tpl, content); err != nil {
		return fmt.Errorf("executing pulse-client.ts template: %w", err)
	}

	fileName, err := processor.ConfinedJoin(p.Output, "pulse-client.ts")
	if err != nil {
		return err
	}
	return p.WriteFileChecked(fileName, p.TrimNewLines(tpl.String()))
}
