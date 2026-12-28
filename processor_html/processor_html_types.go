package processor_html

import (
	"fmt"
	"html/template"
	"log"

	"github.com/go-yaaf/yaaf-code-gen/model"
	"github.com/go-yaaf/yaaf-code-gen/processor"
)

// Generate types index file
func (p *HtmlProcessor) generateTypesIndexHtml(root *template.Template, classGroups []*model.ClassGroup) error {
	fileName, err := processor.ConfinedJoin(p.Output, "types.html")
	if err != nil {
		return err
	}

	data := model.NewTemplateData(p.ApiName, p.ApiVersion)
	data.ClassGroups = classGroups

	return p.writeTemplate(root, fileName, "TYPES_TMPL", data)
}

// Generate types documentation files
func (p *HtmlProcessor) generateTypesHtml(root *template.Template) error {
	classGroups := p.Model.ListClassGroups()

	if err := p.generateTypesIndexHtml(root, classGroups); err != nil {
		return err
	}

	list := p.Model.ListClasses()
	for _, classInfo := range list {
		safeName := processor.SanitizeName(classInfo.Name)
		if safeName == "" {
			log.Printf("skipping class with unsafe name: %q", classInfo.Name)
			continue
		}
		fileName, err := processor.ConfinedJoin(p.Output, fmt.Sprintf("type_%s.html", safeName))
		if err != nil {
			log.Printf("skipping class %q: %v", classInfo.Name, err)
			continue
		}

		data := model.NewTemplateData(p.ApiName, p.ApiVersion)
		data.ClassInfo = classInfo
		data.ClassGroups = classGroups

		if err := p.writeTemplate(root, fileName, "TYPE_TMPL", data); err != nil {
			return err
		}
	}
	return nil
}
