package processor

import (
	"sync"
	"text/template"
)

// TemplateParams is a template parameters
type TemplateParams struct {
	Template string
	FuncMap  template.FuncMap
}

var (
	extTemplatesMu sync.RWMutex
	ExtTemplates   = make(map[string]*TemplateParams)
)

func AddExternalTemplate(name, template string, funcMap template.FuncMap) {
	extTemplatesMu.Lock()
	defer extTemplatesMu.Unlock()
	ExtTemplates[name] = &TemplateParams{Template: template, FuncMap: funcMap}
}

func GetExternalTemplate(name string, defaultTemplate string, defaultMap template.FuncMap) *TemplateParams {
	extTemplatesMu.RLock()
	tmpl, ok := ExtTemplates[name]
	extTemplatesMu.RUnlock()
	if ok {
		return tmpl
	}
	return &TemplateParams{Template: defaultTemplate, FuncMap: defaultMap}
}
