package processor_html

import (
	"fmt"
	"html/template"
	"log"

	"github.com/go-yaaf/yaaf-code-gen/model"
	"github.com/go-yaaf/yaaf-code-gen/processor"
)

// Generate enums index file
func (p *HtmlProcessor) generateEnumsIndexHtml(root *template.Template, enumList []*model.EnumInfo) error {
	fileName, err := processor.ConfinedJoin(p.Output, "enums.html")
	if err != nil {
		return err
	}

	data := model.NewTemplateData(p.ApiName, p.ApiVersion)
	data.EnumList = enumList

	return p.writeTemplate(root, fileName, "ENUMS_TMPL", data)
}

// Generate enums documentation files
func (p *HtmlProcessor) generateEnumsHtml(root *template.Template) error {
	list := p.Model.ListEnums()

	if err := p.generateEnumsIndexHtml(root, list); err != nil {
		return err
	}

	for _, enumInfo := range list {
		safeName := processor.SanitizeName(enumInfo.Name)
		if safeName == "" {
			log.Printf("skipping enum with unsafe name: %q", enumInfo.Name)
			continue
		}
		fileName, err := processor.ConfinedJoin(p.Output, fmt.Sprintf("type_%s.html", safeName))
		if err != nil {
			log.Printf("skipping enum %q: %v", enumInfo.Name, err)
			continue
		}

		data := model.NewTemplateData(p.ApiName, p.ApiVersion)
		data.EnumList = list
		data.EnumInfo = enumInfo

		if err := p.writeTemplate(root, fileName, "ENUM_TMPL", data); err != nil {
			return err
		}
	}
	return nil
}
