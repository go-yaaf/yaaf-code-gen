package processor_html

import (
	"fmt"
	"html/template"
	"os"
	"sync"

	"github.com/go-yaaf/yaaf-code-gen/model"
	"github.com/go-yaaf/yaaf-code-gen/processor"
	"github.com/go-yaaf/yaaf-code-gen/templates/docs"
)

var (
	htmlProcessorMu   sync.RWMutex
	htmlProcessorInst *HtmlProcessor

	rootTmplOnce sync.Once
	rootTmpl     *template.Template
	rootTmplErr  error
)

// HtmlProcessor - HTML processor converts meta model to HTML documentation files
type HtmlProcessor struct {
	processor.BaseProcessor
}

// NewHtmlProcessor - Factory method
func NewHtmlProcessor(m *model.MetaModel, output, apiName, apiVersion string) processor.Processor {
	p := &HtmlProcessor{BaseProcessor: processor.BaseProcessor{
		Output:     output,
		Model:      m,
		ApiName:    apiName,
		ApiVersion: apiVersion,
	}}
	htmlProcessorMu.Lock()
	htmlProcessorInst = p
	htmlProcessorMu.Unlock()
	return p
}

func GetHtmlProcessor() *HtmlProcessor {
	htmlProcessorMu.RLock()
	defer htmlProcessorMu.RUnlock()
	return htmlProcessorInst
}

// Start the processor
func (p *HtmlProcessor) Start() error {
	if err := p.EnsureDir(p.Output); err != nil {
		return err
	}

	root, err := p.getRootTemplate()
	if err != nil {
		return err
	}

	// Generate styles directly without parsing CSS through html/template
	if err := p.generateStylesheet(); err != nil {
		return err
	}

	// Generate root Index
	if err := p.generateIndexHtml(root); err != nil {
		return err
	}

	// Generate all enums
	if err := p.generateEnumsHtml(root); err != nil {
		return err
	}

	// Generate all classes
	if err := p.generateTypesHtml(root); err != nil {
		return err
	}

	// Generate all services
	return p.generateServicesHtml(root)
}

// getRootTemplate parses and caches the HTML templates once per process.
func (p *HtmlProcessor) getRootTemplate() (*template.Template, error) {
	rootTmplOnce.Do(func() {
		tmpl := template.New("base")

		templatesToParse := map[string]string{
			"INDEX_TMPL":        docs.INDEX_TMPL,
			"HEAD_TMPL":         docs.HEAD_TMPL,
			"HEADER_TMPL":       docs.HEADER_TMPL,
			"TYPES_TMPL":        docs.TYPES_TMPL,
			"TYPE_TMPL":         docs.TYPE_TMPL,
			"FIELDS_TMPL":       docs.FIELDS_TMPL,
			"TYPE_FIELDS_TMPL":  docs.TYPE_FIELDS_TMPL,
			"TYPE_EXAMPLE_TMPL": docs.TYPE_EXAMPLE_TMPL,
			"TYPE_NAME_TMPL":    docs.TYPE_NAME_TMPL,
			"SERVICE_TMPL":      docs.SERVICE_TMPL,
			"METHOD_TMPL":       docs.METHOD_TMPL,
			"EXAMPLE_TMPL":      docs.EXAMPLE_TMPL,
			"PARAM_TMPL":        docs.PARAM_TMPL,
			"PARAMS_TMPL":       docs.PARAMS_TMPL,
			"ENUMS_TMPL":        docs.ENUMS_TMPL,
			"ENUM_TMPL":         docs.ENUM_TMPL,
			"ENUM_HEADER_TMPL":  docs.ENUM_HEADER_TMPL,
			"ENUM_VALUES_TMPL":  docs.ENUM_VALUES_TMPL,
			"GENERIC_VAR_TMPL":  docs.GENERIC_VAR_TMPL,
		}

		for name, content := range templatesToParse {
			if _, err := tmpl.New(name).Parse(content); err != nil {
				rootTmplErr = fmt.Errorf("parsing template %s: %w", name, err)
				return
			}
		}
		rootTmpl = tmpl
	})

	if rootTmplErr != nil {
		return nil, rootTmplErr
	}
	return rootTmpl, nil
}

// writeTemplate executes tmplName with data into filePath and checks write/close errors.
func (p *HtmlProcessor) writeTemplate(root *template.Template, filePath, tmplName string, data any) (err error) {
	f, err := os.Create(filePath)
	if err != nil {
		return fmt.Errorf("creating file %q: %w", filePath, err)
	}
	defer func() {
		if cerr := f.Close(); cerr != nil && err == nil {
			err = fmt.Errorf("closing file %q: %w", filePath, cerr)
		}
	}()
	if err = root.ExecuteTemplate(f, tmplName, data); err != nil {
		return fmt.Errorf("executing template %s for %q: %w", tmplName, filePath, err)
	}
	return nil
}

// Generate main index file
func (p *HtmlProcessor) generateIndexHtml(root *template.Template) error {
	fileName, err := processor.ConfinedJoin(p.Output, "index.html")
	if err != nil {
		return err
	}

	data := model.NewTemplateData(p.ApiName, p.ApiVersion)
	data.ServiceGroups = p.Model.ListServiceGroups("")

	return p.writeTemplate(root, fileName, "INDEX_TMPL", data)
}

// Generate main stylesheet file directly (avoids parsing ~3 MB CSS as html/template)
func (p *HtmlProcessor) generateStylesheet() error {
	fileName, err := processor.ConfinedJoin(p.Output, "styles.css")
	if err != nil {
		return err
	}
	return os.WriteFile(fileName, []byte(docs.STYLES_FULL_TMPL), 0o644)
}
