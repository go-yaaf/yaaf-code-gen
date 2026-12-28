package model

// PackageInfo package information
type PackageInfo struct {
	Name     string                    // Package name
	Docs     []string                  // Package documentation
	Classes  map[string]*ClassInfo     // Map of classes in package
	Enums    map[string]*EnumInfo      // Map of enums in package
	Services map[string]*ServiceInfo   // Map of services in package
	Sockets  map[string]*WebSocketInfo // Map of web sockets
	Aliases  map[string]string         // Map of type aliases
}

func NewPackageInfo(name string) *PackageInfo {
	return &PackageInfo{
		Name:     name,
		Docs:     make([]string, 0),
		Classes:  make(map[string]*ClassInfo),
		Enums:    make(map[string]*EnumInfo),
		Services: make(map[string]*ServiceInfo),
		Sockets:  make(map[string]*WebSocketInfo),
		Aliases:  make(map[string]string),
	}
}

// fill dependencies for classes and services in this package
func (p *PackageInfo) fillDependencies(mm *MetaModel) {
	for _, ci := range p.Classes {
		ci.fillDependencies(mm)
	}
	for _, si := range p.Services {
		si.fillDependencies(mm)
	}
}

// AddAlias add entry to aliases
func (p *PackageInfo) AddAlias(alias, name string) {
	p.Aliases[alias] = name
}

// replaceAliases replaces all aliases for services in this package
func (p *PackageInfo) replaceAliases(mm *MetaModel) {
	for _, si := range p.Services {
		si.replaceAliases(p, mm)
	}
}
