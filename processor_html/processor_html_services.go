package processor_html

import (
	"fmt"
	"html/template"
	"log"

	"github.com/go-yaaf/yaaf-code-gen/model"
	"github.com/go-yaaf/yaaf-code-gen/processor"
)

// Generate services documentation files
func (p *HtmlProcessor) generateServicesHtml(root *template.Template) error {
	list := p.Model.ListServices()
	for _, serviceInfo := range list {
		safeName := processor.SanitizeName(serviceInfo.Name)
		if safeName == "" {
			log.Printf("skipping service with unsafe name: %q", serviceInfo.Name)
			continue
		}
		fileName, err := processor.ConfinedJoin(p.Output, fmt.Sprintf("service_%s.html", safeName))
		if err != nil {
			log.Printf("skipping service %q: %v", serviceInfo.Name, err)
			continue
		}

		data := model.NewTemplateData(p.ApiName, p.ApiVersion)
		data.ServiceInfo = serviceInfo
		data.ServiceGroups = p.Model.ListServiceGroups(serviceInfo.Name)

		if err := p.writeTemplate(root, fileName, "SERVICE_TMPL", data); err != nil {
			return err
		}
	}
	return nil
}
