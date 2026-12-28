package model

import (
	"maps"
	"slices"
	"strings"
)

// region Class Info structure -----------------------------------------------------------------------------------------

// ClassInfo class information
type ClassInfo struct {
	TypeInfo
	IsExtend     bool              // Is extended
	IsGeneric    bool              // Is this is generic class
	GenericTypes []StringKeyValue  // List of generics name to type
	IsVisible    bool              // Is this class is visible for documentation
	IsStream     bool              // Is this class represented as stream
	BaseClass    string            // Base class (empty if class is not extended)
	IsParam      bool              // IS this message is a method input / output param
	Fields       []*FieldInfo      // List of class fields
	Dependencies map[string]string // List of dependencies (class->model)
}

func NewClassInfo(name string, doc ...string) *ClassInfo {
	ci := &ClassInfo{
		TypeInfo: TypeInfo{
			Name:   name,
			TsName: SmallCaps(name),
			Docs:   make([]string, 0),
		},
		IsVisible:    true,
		GenericTypes: make([]StringKeyValue, 0),
		Fields:       make([]*FieldInfo, 0),
		Dependencies: make(map[string]string),
	}

	ci.Docs = append(ci.Docs, doc...)
	return ci
}

// AddField adds field to class
func (ci *ClassInfo) AddField(fName, fType string, doc ...string) {
	fi := NewFieldInfo(fName, doc...)
	fi.Json = SmallCaps(fName)
	fi.Type = fType
	ci.Fields = append(ci.Fields, fi)
}

// GetField gets field by name
func (ci *ClassInfo) GetField(fName string) *FieldInfo {
	for _, fi := range ci.Fields {
		if fi.Name == fName {
			return fi
		}
	}
	return nil
}

// Fill the dependencies map
func (ci *ClassInfo) fillDependencies(mm *MetaModel) {
	// Add dependencies for complex fields
	for _, fi := range ci.Fields {
		if ci.isGenericFieldType(fi.Type) {
			ci.fillGenericFieldDependencies(fi.Type)
			for _, genType := range fi.GenericTypes {
				yTsType := GetTsType(genType.Value)
				ci.fillFieldDependencies(genType.Value, yTsType)
			}
		} else {
			ci.fillFieldDependencies(fi.Type, fi.TsType)
		}
	}

	if len(ci.BaseClass) > 0 {
		ci.Dependencies[ci.BaseClass] = ""
	}

	// Never emit a self-import for recursive types.
	delete(ci.Dependencies, ci.Name)
}

func (ci *ClassInfo) fillFieldDependencies(fieldType string, fieldTsType string) {
	fieldType = strings.TrimSpace(fieldType)
	fieldTsType = strings.TrimSpace(fieldTsType)
	if fieldType == "" || fieldTsType == "" {
		return
	}
	if strings.HasPrefix(fieldType, "[]") {
		inner := strings.TrimPrefix(fieldType, "[]")
		if ci.isGenericFieldType(inner) {
			ci.fillGenericFieldDependencies(inner)
			return
		}
		fieldType = inner
		if strings.HasSuffix(fieldTsType, "[]") {
			fieldTsType = strings.TrimSuffix(fieldTsType, "[]")
		} else if fieldTsType == "" {
			fieldTsType = GetTsType(inner)
		}
	}
	isNative, arr := isNativeType(fieldType)
	if !isNative && !ci.isGenericClassIndex(fieldType) {
		ci.Dependencies[fieldTsType] = arr
	}
}

func (ci *ClassInfo) fillGenericFieldDependencies(fieldType string) {
	fieldType = strings.TrimSpace(fieldType)
	for strings.HasPrefix(fieldType, "[]") {
		fieldType = strings.TrimSpace(strings.TrimPrefix(fieldType, "[]"))
	}

	if strings.HasPrefix(fieldType, "map[") {
		start := strings.IndexByte(fieldType, '[')
		end := findMatchingDelimiter(fieldType, start, '[', ']')
		if start < 0 || end < 0 {
			return
		}
		keyType := strings.TrimSpace(fieldType[start+1 : end])
		valType := strings.TrimSpace(fieldType[end+1:])
		if ci.isGenericFieldType(keyType) {
			ci.fillGenericFieldDependencies(keyType)
		} else {
			ci.fillFieldDependencies(keyType, GetTsType(keyType))
		}
		if ci.isGenericFieldType(valType) {
			ci.fillGenericFieldDependencies(valType)
		} else {
			ci.fillFieldDependencies(valType, GetTsType(valType))
		}
		return
	}

	start := strings.IndexByte(fieldType, '[')
	if start < 0 {
		ci.fillFieldDependencies(fieldType, GetTsType(fieldType))
		return
	}
	if start == 0 {
		return
	}
	xType := strings.TrimSpace(fieldType[:start])
	ci.fillFieldDependencies(xType, GetTsType(xType))

	end := findMatchingDelimiter(fieldType, start, '[', ']')
	if end > start+1 {
		for _, arg := range splitTopLevelArgs(fieldType[start+1 : end]) {
			arg = strings.TrimSpace(arg)
			if arg == "" {
				continue
			}
			if ci.isGenericFieldType(arg) {
				ci.fillGenericFieldDependencies(arg)
			} else {
				ci.fillFieldDependencies(arg, GetTsType(arg))
			}
		}
	}
}

// Check if the field type is part of the generic type list
func (ci *ClassInfo) isGenericClassIndex(fieldType string) bool {
	for _, g := range ci.GenericTypes {
		if g.Key == fieldType {
			return true
		}
	}
	return false
}

func (ci *ClassInfo) isGenericFieldType(fieldType string) bool {
	return strings.Contains(fieldType, "[") && strings.Contains(fieldType, "]")
}

// Clone creates deep cloned object
func (ci *ClassInfo) Clone() *ClassInfo {
	if ci == nil {
		return nil
	}

	cloned := *ci
	cloned.TypeInfo = ci.TypeInfo.clone()
	if ci.Fields != nil {
		cloned.Fields = make([]*FieldInfo, len(ci.Fields))
		for i, fi := range ci.Fields {
			cloned.Fields[i] = fi.Clone()
		}
	}
	cloned.GenericTypes = slices.Clone(ci.GenericTypes)
	cloned.Dependencies = maps.Clone(ci.Dependencies)
	return &cloned
}

// Sample create sample JSON representing the class
func (ci *ClassInfo) Sample() string {
	return CreateClassInfoSample(GetMetaModel(), ci)
}

// endregion
