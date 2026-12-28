package parser

import (
	"fmt"
	"go/ast"
	"strings"

	"github.com/go-yaaf/yaaf-code-gen/model"
)

// processServiceType processes a @Service type declaration.
func (p *FileParser) processServiceType(ti *model.TypeInfo, spec *ast.TypeSpec) error {
	if spec == nil {
		return fmt.Errorf("nil type spec")
	}

	si := model.NewServiceInfo(ti.Name, ti.Docs...)
	si.PackageFullName = ti.PackageFullName
	si.PackageShortName = ti.PackageShortName
	si.TsName = ti.TsName
	si.Headers = ti.Headers
	si.Context = ti.Context
	si.Group = ti.Group
	si.Path = ti.Path

	// Attach any methods parsed before this service declaration.
	if pending, ok := p.pendingMethods[si.Name]; ok {
		for _, mi := range pending {
			mi.ServicePath = si.Path
			si.Methods = append(si.Methods, mi)
		}
		delete(p.pendingMethods, si.Name)
	}

	// Add service to model
	p.Model.AddServiceInfo(si)
	return nil
}

// processServiceMethod processes a method declaration on a service receiver.
func (p *FileParser) processServiceMethod(decl *ast.FuncDecl) error {
	if decl.Recv == nil || len(decl.Recv.List) == 0 {
		return nil
	}

	recvType := decl.Recv.List[0].Type
	if starExp, ok := recvType.(*ast.StarExpr); ok {
		recvType = starExp.X
	}

	serviceName := ""
	if ident, ok := recvType.(*ast.Ident); ok {
		serviceName = ident.Name
	}
	if len(serviceName) == 0 || decl.Doc == nil {
		return nil
	}

	si := p.Model.GetService(serviceName)
	if si == nil {
		tmp := model.NewServiceInfo(serviceName)
		p.processServiceMethodComments(tmp, decl.Name.Name, decl.Doc.List)
		if len(tmp.Methods) > 0 {
			p.pendingMethods[serviceName] = append(p.pendingMethods[serviceName], tmp.Methods...)
		}
		return nil
	}

	p.processServiceMethodComments(si, decl.Name.Name, decl.Doc.List)
	return nil
}

// Process service endpoint comments and extract tags to enrich service class.
func (p *FileParser) processServiceMethodComments(si *model.ServiceInfo, name string, comments []*ast.Comment) {
	mi := si.NewMethodInfo(model.Title(name))

	for _, comment := range comments {
		line := p.trimComment(comment.Text)
		if len(line) == 0 {
			continue
		}

		// ignore IDE comments
		if strings.HasPrefix(line, "region") {
			continue
		}

		// ignore excluded methods
		if strings.HasPrefix(line, "@Exclude") {
			continue
		}

		if strings.HasPrefix(line, "@Http:") {
			mi.SetAction(p.getTagValue(line, "@Http:"))
		} else if strings.HasPrefix(line, "@Context:") {
			mi.Context = p.getTagValue(line, "@Context:")
		} else if strings.HasPrefix(line, "@Return:") {
			returnClass := p.getTagValue(line, "@Return:")
			mi.Return = model.NewClassInfo(returnClass)
			mi.SetReturnType(returnClass)
		} else if strings.HasPrefix(line, "@PathParam:") {
			mi.AddPathParam(p.getTagValue(line, "@PathParam:"))
		} else if strings.HasPrefix(line, "@QueryParam:") {
			mi.AddQueryParam(p.getTagValue(line, "@QueryParam:"))
		} else if strings.HasPrefix(line, "@BodyParam:") {
			mi.AddBodyParam(p.getTagValue(line, "@BodyParam:"))
		} else if strings.HasPrefix(line, "@FileParam:") {
			mi.AddFileParam(p.getTagValue(line, "@FileParam:"))
		} else if strings.HasPrefix(line, "@Upload:") {
			mi.SetUploadFunction(p.getTagValue(line, "@Upload:"))
		} else {
			mi.Docs = append(mi.Docs, line)
		}
	}

	// Add only REST service methods (whose HTTP method is not empty)
	if len(mi.Method) > 0 {
		si.Methods = append(si.Methods, mi)
	}
}
