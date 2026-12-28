package model

import (
	"encoding/json"
	"fmt"
	"sort"
	"sync"
	"unicode"
	"unicode/utf8"

	"github.com/go-yaaf/yaaf-common/entity"
)

var (
	metaModelMu   sync.RWMutex
	metaModelInst *MetaModel
)

func GetMetaModel() *MetaModel {
	metaModelMu.RLock()
	defer metaModelMu.RUnlock()
	return metaModelInst
}

// StringKeyValue is a key-value pair of strings
type StringKeyValue entity.Tuple[string, string]

// region Meta Model structure -----------------------------------------------------------------------------------------

// MetaModel is the meta description of all types and services
type MetaModel struct {
	Packages map[string]*PackageInfo
}

func NewMetaModel() *MetaModel {
	mm := &MetaModel{
		Packages: make(map[string]*PackageInfo),
	}
	metaModelMu.Lock()
	metaModelInst = mm
	metaModelMu.Unlock()
	return mm
}

// GetPackage get package by name or create one if not exists
func (m *MetaModel) GetPackage(name string) *PackageInfo {
	if len(name) == 0 {
		name = "model"
	}

	if pkg, ok := m.Packages[name]; ok {
		return pkg
	}
	pkg := NewPackageInfo(name)
	m.Packages[name] = pkg
	return pkg
}

// AddClassInfo add new class to the model
func (m *MetaModel) AddClassInfo(ci *ClassInfo) {
	pkg := m.GetPackage(ci.PackageFullName)
	pkg.Classes[ci.Name] = ci
}

// AddAlias add new type alias
func (m *MetaModel) AddAlias(packageName string, alias, name string) {
	pkg := m.GetPackage(packageName)
	pkg.AddAlias(alias, name)
}

// AddEnumInfo add new enum to the model
func (m *MetaModel) AddEnumInfo(ei *EnumInfo) {
	pkg := m.GetPackage(ei.PackageFullName)
	pkg.Enums[ei.Name] = ei
}

// AddServiceInfo add new service to the model
func (m *MetaModel) AddServiceInfo(si *ServiceInfo) {
	pkg := m.GetPackage(si.PackageFullName)
	pkg.Services[si.Name] = si
}

// GetEnum look for the enum by name in all the packages
func (m *MetaModel) GetEnum(name string) *EnumInfo {
	for _, pkg := range m.Packages {
		if val, ok := pkg.Enums[name]; ok {
			return val
		}
	}
	return nil
}

// GetService look for the service by name in all the packages
func (m *MetaModel) GetService(name string) *ServiceInfo {
	for _, pkg := range m.Packages {
		if val, ok := pkg.Services[name]; ok {
			return val
		}
	}
	return nil
}

func (m *MetaModel) String() string {
	bytes, err := json.MarshalIndent(m, "", "    ")
	if err != nil {
		return err.Error()
	}
	return string(bytes)
}

// FillDependencies fill class and service dependencies
func (m *MetaModel) FillDependencies() {
	for _, pkg := range m.Packages {
		pkg.fillDependencies(m)
	}
}

func (m *MetaModel) ReplaceAliases() {
	for _, pkg := range m.Packages {
		pkg.replaceAliases(m)
	}
}

// GetAllClassFields return an array of field info for all class fields
func (m *MetaModel) GetAllClassFields(className string) []*FieldInfo {
	result := make([]*FieldInfo, 0)
	visited := make(map[string]bool)
	m.getAllClassFields(className, &result, visited)

	// fill default value
	for _, fi := range result {
		fi.DefaultValue = m.getDefaultValue(fi.TsType)
	}
	return result
}

// getAllClassFields internal recursive function to return an array of field info for all class fields
func (m *MetaModel) getAllClassFields(className string, arr *[]*FieldInfo, visited map[string]bool) {
	if className == "" || visited[className] {
		return
	}
	visited[className] = true
	ci := m.FindClass(className)
	if ci == nil {
		return
	}
	// Get parent class fields
	if len(ci.BaseClass) > 0 {
		m.getAllClassFields(ci.BaseClass, arr, visited)
	}
	*arr = append(*arr, ci.Fields...)
}

// GetFactoryMethods accepts type list and return factory methods for all types that are complex classes
func (m *MetaModel) GetFactoryMethods(list []string) []string {
	result := make([]string, 0)

	for _, className := range list {
		if ci := m.FindClass(className); ci != nil {
			if !ci.IsGeneric {
				result = append(result, fmt.Sprintf("New%s", className))
			}
		}
	}

	return result
}

// FindClass find class info in all the packages
func (m *MetaModel) FindClass(className string) *ClassInfo {
	for _, pkg := range m.Packages {
		if ci, ok := pkg.Classes[className]; ok {
			return ci
		}
	}
	return nil
}

// FindEnum find enum info in all the packages
func (m *MetaModel) FindEnum(enumName string) *EnumInfo {
	for _, pkg := range m.Packages {
		if ei, ok := pkg.Enums[enumName]; ok {
			return ei
		}
	}
	return nil
}

func (m *MetaModel) getDefaultValue(tsType string) string {
	switch tsType {
	case "string":
		return "''"
	case "number":
		return "0"
	case "boolean":
		return "false"
	case "any", "Json", "Record<string,any>", "Record<string,object>":
		return "{}"
	}
	if ei := m.GetEnum(tsType); ei != nil {
		return "0"
	}
	if ci := m.FindClass(tsType); ci != nil {
		return fmt.Sprintf("New%s()", tsType)
	}
	return ""
}

// endregion

// region Internal helper functions ------------------------------------------------------------------------------------

// SmallCaps Convert big Caps to small Caps
func SmallCaps(name string) string {
	if len(name) == 0 {
		return ""
	}
	r, size := utf8.DecodeRuneInString(name)
	return string(unicode.ToLower(r)) + name[size:]
}

// Title converts name to Title (first letter upper Caps)
func Title(name string) string {
	if len(name) == 0 {
		return ""
	}
	r, size := utf8.DecodeRuneInString(name)
	return string(unicode.ToUpper(r)) + name[size:]
}

// endregion

// region Element lists helper functions -------------------------------------------------------------------------------

// ListServices get a sorted list of all services
func (m *MetaModel) ListServices() []*ServiceInfo {
	result := make([]*ServiceInfo, 0)

	for _, pkg := range m.Packages {
		for _, s := range pkg.Services {
			result = append(result, s)
		}
	}

	sort.Slice(result, func(i, j int) bool {
		return result[i].Name < result[j].Name
	})
	return result
}

// ListClasses get a sorted list of all classes
func (m *MetaModel) ListClasses() []*ClassInfo {
	result := make([]*ClassInfo, 0)

	for _, pkg := range m.Packages {
		for _, s := range pkg.Classes {
			result = append(result, s)
		}
	}

	sort.Slice(result, func(i, j int) bool {
		return result[i].Name < result[j].Name
	})
	return result
}

// ListEnums get a sorted list of all enums
func (m *MetaModel) ListEnums() []*EnumInfo {
	result := make([]*EnumInfo, 0)

	for _, pkg := range m.Packages {
		for _, s := range pkg.Enums {
			result = append(result, s)
		}
	}

	sort.Slice(result, func(i, j int) bool {
		return result[i].Name < result[j].Name
	})
	return result
}

// ListWebSockets get a sorted list of all web-sockets
func (m *MetaModel) ListWebSockets() []*WebSocketInfo {
	result := make([]*WebSocketInfo, 0)

	for _, pkg := range m.Packages {
		for _, s := range pkg.Sockets {
			result = append(result, s)
		}
	}

	sort.Slice(result, func(i, j int) bool {
		return result[i].Name < result[j].Name
	})
	return result
}

// endregion

// region Element Groups helper functions ------------------------------------------------------------------------------

// ListServiceGroups get a sorted list of all groups of services
func (m *MetaModel) ListServiceGroups(selected string) []*ServiceGroup {
	services := make([]*ServiceInfo, 0)
	for _, pkg := range m.Packages {
		for _, s := range pkg.Services {
			s2 := s.Clone()
			if s2.Name == selected {
				s2.Type = "selected"
			}
			services = append(services, s2)
		}
	}

	sort.Slice(services, func(i, j int) bool {
		return services[i].Name < services[j].Name
	})

	groupMap := make(map[string]*ServiceGroup)
	groups := make([]*ServiceGroup, 0)
	for _, s := range services {
		if grp, ok := groupMap[s.Group]; ok {
			grp.AddService(s)
		} else {
			grp := NewServiceGroup(s.Group, s)
			groupMap[s.Group] = grp
			groups = append(groups, grp)
		}
	}

	sort.Slice(groups, func(i, j int) bool {
		return groups[i].Name < groups[j].Name
	})
	return groups
}

// ListClassGroups get a sorted list of all groups of classes
func (m *MetaModel) ListClassGroups() []*ClassGroup {
	classes := make([]*ClassInfo, 0)
	for _, pkg := range m.Packages {
		for _, c := range pkg.Classes {
			classes = append(classes, c.Clone())
		}
	}

	sort.Slice(classes, func(i, j int) bool {
		return classes[i].Name < classes[j].Name
	})

	groupMap := make(map[string]*ClassGroup)
	groups := make([]*ClassGroup, 0)
	for _, c := range classes {
		if grp, ok := groupMap[c.Group]; ok {
			grp.AddClass(c)
		} else {
			grp := NewClassGroup(c.Group, c)
			groupMap[c.Group] = grp
			groups = append(groups, grp)
		}
	}

	sort.Slice(groups, func(i, j int) bool {
		return groups[i].Name < groups[j].Name
	})
	return groups
}

// ListEnumGroups get a sorted list of all groups of enums
func (m *MetaModel) ListEnumGroups() []*EnumGroup {
	enums := make([]*EnumInfo, 0)
	for _, pkg := range m.Packages {
		for _, e := range pkg.Enums {
			enums = append(enums, e.Clone())
		}
	}

	sort.Slice(enums, func(i, j int) bool {
		return enums[i].Name < enums[j].Name
	})

	groupMap := make(map[string]*EnumGroup)
	groups := make([]*EnumGroup, 0)
	for _, e := range enums {
		if grp, ok := groupMap[e.Group]; ok {
			grp.AddEnum(e)
		} else {
			grp := NewEnumsGroup(e.Group, e)
			groupMap[e.Group] = grp
			groups = append(groups, grp)
		}
	}

	sort.Slice(groups, func(i, j int) bool {
		return groups[i].Name < groups[j].Name
	})
	return groups
}

// endregion
