package model

import (
	"fmt"
	"maps"
	"path"
	"slices"
	"strings"
)

// region Service Info structure ---------------------------------------------------------------------------------------

// ServiceInfo service information
type ServiceInfo struct {
	TypeInfo
	Path         string            // Service URI path
	Methods      []*MethodInfo     // List of service methods
	Dependencies map[string]string // List of dependencies (class->model)
}

func NewServiceInfo(name string, doc ...string) *ServiceInfo {
	si := &ServiceInfo{
		TypeInfo: TypeInfo{
			Name:    name,
			TsName:  SmallCaps(name),
			Docs:    make([]string, 0),
			Headers: make([]string, 0),
		},
		Methods:      make([]*MethodInfo, 0),
		Dependencies: make(map[string]string),
	}
	si.Docs = append(si.Docs, doc...)
	return si
}

// Fill the dependencies map
func (s *ServiceInfo) fillDependencies(mm *MetaModel) {
	for _, mi := range s.Methods {
		// Check Path parameters
		for _, pp := range mi.PathParams {
			s.addDependency(pp.Type)
		}

		// Check Query parameters
		for _, qp := range mi.QueryParams {
			s.addDependency(qp.Type)
		}

		// Check Body parameter
		if mi.BodyParam != nil {
			tn := NewTypeNode(mi.BodyParam.Type)
			s.addNodeDependencies(tn)
		}

		// Check Return parameter
		if mi.ReturnType != nil {
			s.addNodeDependencies(mi.ReturnType)
		}
	}
}

func (s *ServiceInfo) addNodeDependencies(node *TypeNode) {
	if node == nil {
		return
	}
	s.addDependency(node.Name)
	for _, arg := range node.Args {
		s.addNodeDependencies(arg)
	}
}

func (s *ServiceInfo) addDependency(name string) {
	if len(name) == 0 {
		return
	}

	// remove array mark
	name = strings.ReplaceAll(name, "[]", "")
	name = strings.TrimSpace(name)
	if len(name) == 0 {
		return
	}

	if isNative, arr := isNativeType(name); !isNative {
		s.Dependencies[name] = arr
	}
}

// Replace all aliases
func (s *ServiceInfo) replaceAliases(pi *PackageInfo, mm *MetaModel) {
	for _, mi := range s.Methods {
		// Replace Return parameter
		replaceTypeNode(mi.ReturnType, pi, mm)
		mi.ReturnClass = replaceClassNode(mi.ReturnClass, pi, mm)
		if mi.Return != nil {
			mi.Return.Name = mi.ReturnClass
		}
	}
}

func (s *ServiceInfo) NewMethodInfo(name string) *MethodInfo {
	return &MethodInfo{
		Name:        name,
		TsName:      SmallCaps(name),
		Docs:        make([]string, 0),
		Headers:     make([]string, 0),
		PathParams:  make([]*ParamInfo, 0),
		QueryParams: make([]*ParamInfo, 0),
		ServicePath: s.Path,
	}
}

// Clone create deep clone of this object
func (s *ServiceInfo) Clone() *ServiceInfo {
	if s == nil {
		return nil
	}

	cloned := *s
	cloned.TypeInfo = s.TypeInfo.clone()
	if s.Methods != nil {
		cloned.Methods = make([]*MethodInfo, len(s.Methods))
		for i, mi := range s.Methods {
			cloned.Methods[i] = mi.Clone()
		}
	}
	cloned.Dependencies = maps.Clone(s.Dependencies)
	return &cloned
}

func lookupAlias(name string, pi *PackageInfo, mm *MetaModel) (string, bool) {
	if pi != nil {
		if alias, ok := pi.Aliases[name]; ok {
			return alias, true
		}
	}
	if mm != nil {
		for _, pkg := range mm.Packages {
			if alias, ok := pkg.Aliases[name]; ok {
				return alias, true
			}
		}
	}
	return "", false
}

// replaceClassNode replaces aliases in a generic class string like EntityResponse<StringIntValue<int>>
// while preserving nested generic structure.
func replaceClassNode(class string, pi *PackageInfo, mm *MetaModel) string {
	trimmed := strings.TrimSpace(class)
	if trimmed == "" {
		return ""
	}
	node := NewTypeNode(trimmed)
	if node == nil {
		if alias, ok := lookupAlias(trimmed, pi, mm); ok {
			return alias
		}
		return trimmed
	}
	replaceTypeNode(node, pi, mm)
	return formatTypeNode(node)
}

func formatTypeNode(node *TypeNode) string {
	if node == nil {
		return ""
	}
	var b strings.Builder
	if node.IsArray {
		b.WriteString("[]")
	}
	b.WriteString(node.Name)
	if len(node.Args) > 0 {
		b.WriteByte('<')
		for i, arg := range node.Args {
			if i > 0 {
				b.WriteString(", ")
			}
			b.WriteString(formatTypeNode(arg))
		}
		b.WriteByte('>')
	}
	return b.String()
}

func replaceTypeNode(node *TypeNode, pi *PackageInfo, mm *MetaModel) {
	if node == nil {
		return
	}
	for _, arg := range node.Args {
		replaceTypeNode(arg, pi, mm)
	}
	if returnClass, ok := lookupAlias(node.Name, pi, mm); ok {
		node.Name = returnClass
	}
}

// MethodInfo service method information
type MethodInfo struct {
	Name              string       // Name of the service method
	TsName            string       // Type Script method name (small caps)
	Method            string       // HTTP method: GET | POST | PUT | DELETE | PATCH
	Path              string       // Method URI path
	ServicePath       string       // Parent service path
	Docs              []string     // Documentation
	Headers           []string     // List of Http headers for this method
	PathParams        []*ParamInfo // List of service path parameters
	QueryParams       []*ParamInfo // List of service query parameters
	BodyParam         *ParamInfo   // Body
	FileParam         *ParamInfo   // File param (for upload)
	StreamsRequest    bool         // Is stream
	Return            *ClassInfo   // Return class info
	ReturnType        *TypeNode    // Return type node
	ReturnClass       string       // Return class name
	Context           string       // Context (objects)
	IsSocketMessage   bool         // Is this method represents socket message
	IsFileUpload      bool         // Is this method represents file upload handler
	SocketMessageType string       // Is method is socket message of type Request | Response
}

// FullPath returns the path of the method combined with the service path
func (m *MethodInfo) FullPath() string {
	return path.Join(m.ServicePath, m.Path)
}

// ReturnLink creates link to a complex object
func (m *MethodInfo) ReturnLink() string {
	if m.ReturnType == nil {
		return "#"
	}

	if len(m.ReturnType.Args) == 0 {
		return fmt.Sprintf("type_%s.html", m.ReturnType.Name)
	}
	return fmt.Sprintf("type_%s.html", m.ReturnType.Args[0].Name)
}

// SetAction decompose action parameters (http verb + http path)
func (m *MethodInfo) SetAction(action string) {
	items := strings.Fields(action)
	if len(items) > 1 {
		m.Method = strings.ToUpper(items[0])
		m.Path = items[1]
	} else if len(items) == 1 {
		m.Method = "GET"
		m.Path = items[0]
	}
}

func parseParam(params, paramType string) *ParamInfo {
	items := strings.Split(params, "|")
	if len(items) == 0 {
		return nil
	}

	name := strings.TrimSpace(items[0])
	pi := NewParamInfo(name)
	pi.ParamType = paramType

	if len(items) > 1 {
		pt := strings.TrimSpace(items[1])
		if strings.HasPrefix(pt, "[]") {
			pi.Type = strings.TrimSpace(pt[2:])
			pi.IsArray = true
		} else {
			pi.Type = pt
		}
	}
	if len(items) > 2 {
		pi.Docs = append(pi.Docs, strings.TrimSpace(items[2]))
	}
	return pi
}

// AddPathParam decompose path parameters (name | type | description)
func (m *MethodInfo) AddPathParam(params string) {
	if pi := parseParam(params, "path"); pi != nil {
		m.PathParams = append(m.PathParams, pi)
	}
}

// AddQueryParam decompose query parameters (name | type | description)
func (m *MethodInfo) AddQueryParam(params string) {
	if pi := parseParam(params, "query"); pi != nil {
		m.QueryParams = append(m.QueryParams, pi)
	}
}

// AddBodyParam decompose body parameter (name | type | description)
func (m *MethodInfo) AddBodyParam(params string) {
	if pi := parseParam(params, "body"); pi != nil {
		m.BodyParam = pi
	}
}

// AddFileParam decompose file parameter (name | type | description)
func (m *MethodInfo) AddFileParam(params string) {
	if pi := parseParam(params, "file"); pi != nil {
		m.FileParam = pi
	}
}

// SetUploadFunction decompose upload parameter
func (m *MethodInfo) SetUploadFunction(name string) {
	m.Name = name
	m.TsName = SmallCaps(name)
	m.IsFileUpload = true
}

func (m *MethodInfo) SetReturnType(returnClass string) {
	m.ReturnClass = returnClass
	if returnClass == "StreamContent" {
		if m.Return == nil {
			m.Return = NewClassInfo(returnClass)
		}
		m.Return.IsStream = true
	}

	// Set Generics
	m.ReturnType = NewTypeNode(returnClass)
}

// GetTsReturnType build the TypeScript representation of the return type
func (m *MethodInfo) GetTsReturnType() string {
	if m.ReturnType == nil {
		return "void"
	}
	return buildTsType(m.ReturnType)
}

// Clone creates deep cloned object
func (m *MethodInfo) Clone() *MethodInfo {
	if m == nil {
		return nil
	}

	cloned := *m
	cloned.Docs = slices.Clone(m.Docs)
	cloned.Headers = slices.Clone(m.Headers)
	if m.PathParams != nil {
		cloned.PathParams = make([]*ParamInfo, len(m.PathParams))
		for i, pi := range m.PathParams {
			cloned.PathParams[i] = pi.Clone()
		}
	}
	if m.QueryParams != nil {
		cloned.QueryParams = make([]*ParamInfo, len(m.QueryParams))
		for i, pi := range m.QueryParams {
			cloned.QueryParams[i] = pi.Clone()
		}
	}
	cloned.BodyParam = m.BodyParam.Clone()
	cloned.FileParam = m.FileParam.Clone()
	cloned.Return = m.Return.Clone()
	cloned.ReturnType = m.ReturnType.Clone()
	return &cloned
}

// SampleRequest create sample HTTP request
func (m *MethodInfo) SampleRequest() string {
	return CreateMethodRequestSample(GetMetaModel(), m)
}

// SampleResponse create sample HTTP response
func (m *MethodInfo) SampleResponse() string {
	return CreateMethodResponseSample(GetMetaModel(), m)
}

func buildTsType(node *TypeNode) string {
	if node == nil {
		return ""
	}

	var builder strings.Builder
	builder.WriteString(GetTsType(node.Name))

	if len(node.Args) > 0 {
		builder.WriteString("<")
		for i, arg := range node.Args {
			builder.WriteString(buildTsType(arg))
			if i < len(node.Args)-1 {
				builder.WriteString(", ")
			}
		}
		builder.WriteString(">")
	}

	if node.IsArray {
		builder.WriteString("[]")
	}
	return builder.String()
}

// ParamInfo method parameter information
type ParamInfo struct {
	Name      string   // Parameter name
	TsName    string   // TypeScript field name (small caps)
	Json      string   // Json name (small capital)
	Type      string   // Parameter value type
	IsArray   bool     // Is it array
	ParamType string   // How parameter is passed: path | query | body | file
	Docs      []string // Field documentation
}

func NewParamInfo(name string) *ParamInfo {
	return &ParamInfo{
		Name:   name,
		TsName: SmallCaps(name),
		Json:   SmallCaps(name),
		Docs:   make([]string, 0),
	}
}

// Clone creates deep cloned object
func (p *ParamInfo) Clone() *ParamInfo {
	if p == nil {
		return nil
	}

	cloned := *p
	cloned.Docs = slices.Clone(p.Docs)
	return &cloned
}

// Link creates link to a complex object
func (p *ParamInfo) Link() string {
	mm := GetMetaModel()
	if mm != nil {
		if ci := mm.FindClass(p.Type); ci != nil {
			return fmt.Sprintf("type_%s.html", ci.Name)
		}
		if ei := mm.FindEnum(p.Type); ei != nil {
			return fmt.Sprintf("type_%s.html", ei.Name)
		}
	}
	return fmt.Sprintf("#%s", p.Type)
}

type TypeNode struct {
	Name    string      `json:"name"`
	IsArray bool        `json:"isArray,omitempty"`
	Args    []*TypeNode `json:"args,omitempty"`
}

func NewTypeNode(input string) *TypeNode {
	p := newGenericsParser(input)
	node, err := p.parseType(0)
	if err != nil {
		return nil
	}
	return node
}

// Clone creates deep cloned object
func (t *TypeNode) Clone() *TypeNode {
	if t == nil {
		return nil
	}

	cloned := *t
	if t.Args != nil {
		cloned.Args = make([]*TypeNode, len(t.Args))
		for i, arg := range t.Args {
			cloned.Args[i] = arg.Clone()
		}
	}
	return &cloned
}

// endregion

// region Service Group structure --------------------------------------------------------------------------------------

// ServiceGroup service information
type ServiceGroup struct {
	Name string         // Name of resource group
	List []*ServiceInfo // List of services
}

func NewServiceGroup(name string, services ...*ServiceInfo) *ServiceGroup {
	sg := &ServiceGroup{
		Name: name,
		List: make([]*ServiceInfo, 0, len(services)),
	}
	sg.List = append(sg.List, services...)
	return sg
}

func (sg *ServiceGroup) AddService(info *ServiceInfo) {
	sg.List = append(sg.List, info)
}

// endregion

// region Type Group structure -----------------------------------------------------------------------------------------

// ClassGroup service information
type ClassGroup struct {
	Name string       // Name of resource group
	List []*ClassInfo // List of types
}

func NewClassGroup(name string, types ...*ClassInfo) *ClassGroup {
	sg := &ClassGroup{
		Name: name,
		List: make([]*ClassInfo, 0, len(types)),
	}
	sg.List = append(sg.List, types...)
	return sg
}

func (sg *ClassGroup) AddClass(info *ClassInfo) {
	sg.List = append(sg.List, info)
}

// endregion

// region Enum Group structure -----------------------------------------------------------------------------------------

// EnumGroup groups of related enums
type EnumGroup struct {
	Name string      // Name of resource group
	List []*EnumInfo // List of types
}

func NewEnumsGroup(name string, enums ...*EnumInfo) *EnumGroup {
	sg := &EnumGroup{
		Name: name,
		List: make([]*EnumInfo, 0, len(enums)),
	}
	sg.List = append(sg.List, enums...)
	return sg
}

func (sg *EnumGroup) AddEnum(info *EnumInfo) {
	sg.List = append(sg.List, info)
}

// endregion
