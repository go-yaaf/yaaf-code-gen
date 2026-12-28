package processor

import (
	"fmt"
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/go-yaaf/yaaf-code-gen/model"
)

// ToCamelCase lowercases the first UTF-8 rune of s. Returns "" for empty input.
func ToCamelCase(s string) string {
	if s == "" {
		return ""
	}
	r, size := utf8.DecodeRuneInString(s)
	return string(unicode.ToLower(r)) + s[size:]
}

// ToCapitalCase uppercases the first UTF-8 rune and lowercases the rest. Returns "" for empty input.
func ToCapitalCase(s string) string {
	if s == "" {
		return ""
	}
	r, size := utf8.DecodeRuneInString(s)
	return string(unicode.ToUpper(r)) + strings.ToLower(s[size:])
}

// ToDisplayName converts SNAKE_CASE to Title Case, skipping empty segments.
func ToDisplayName(s string) string {
	parts := strings.Split(s, "_")
	caps := make([]string, 0, len(parts))
	for _, part := range parts {
		if part == "" {
			continue
		}
		caps = append(caps, ToCapitalCase(part))
	}
	return strings.Join(caps, " ")
}

// EscapeTsSingleQuote escapes a string for safe interpolation inside single-quoted TS string literals.
func EscapeTsSingleQuote(s string) string {
	replacer := strings.NewReplacer(
		`\`, `\\`,
		`'`, `\'`,
		"\n", `\n`,
		"\r", `\r`,
	)
	return replacer.Replace(s)
}

// EscapeTsBacktick escapes a string for safe interpolation inside JS/TS template literals.
func EscapeTsBacktick(s string) string {
	replacer := strings.NewReplacer(
		`\`, `\\`,
		"`", "\\`",
		`${`, `\${`,
		"\n", `\n`,
		"\r", `\r`,
	)
	return replacer.Replace(s)
}

// CollectFlagEnums returns the set of enum names marked as flags in m.
func CollectFlagEnums(m *model.MetaModel) map[string]bool {
	flags := make(map[string]bool)
	if m == nil {
		return flags
	}
	for _, pkg := range m.Packages {
		for _, enum := range pkg.Enums {
			if enum.IsFlags {
				flags[enum.Name] = true
			}
		}
	}
	return flags
}

// ResolveTsType converts a Go/annotation type to TypeScript, mapping flag enums to "number".
func ResolveTsType(pType string, flagEnums map[string]bool) string {
	trimmed := strings.TrimSpace(pType)
	if flagEnums != nil && flagEnums[trimmed] {
		return "number"
	}
	return model.GetTsType(trimmed)
}

// BuildClassConstructor renders a TypeScript class constructor from its own fields.
func BuildClassConstructor(class model.ClassInfo) string {
	var b strings.Builder
	b.WriteString("    constructor(")
	for i, field := range class.Fields {
		if i > 0 {
			b.WriteString(", ")
		}
		b.WriteString(field.Json)
		b.WriteString("?: ")
		b.WriteString(field.TsType)
		if field.IsArray {
			b.WriteString("[]")
		}
	}
	b.WriteString(") {\n")
	for _, field := range class.Fields {
		fmt.Fprintf(&b, "        if (%s !== undefined) { this.%s = %s; }\n", field.Json, field.Json, field.Json)
	}
	b.WriteString("    }\n")
	return b.String()
}

// BuildClassImports renders deterministic sorted import statements for a class's dependencies.
func BuildClassImports(class model.ClassInfo) string {
	if len(class.Dependencies) == 0 {
		return ""
	}
	names := make([]string, 0, len(class.Dependencies))
	for className := range class.Dependencies {
		if className == "" || className == class.Name {
			continue
		}
		names = append(names, className)
	}
	sort.Strings(names)

	var b strings.Builder
	for _, className := range names {
		fmt.Fprintf(&b, "import { %s } from './%s';\n", className, className)
	}
	return b.String()
}

var nonFactoryTypes = map[string]bool{
	"string":                true,
	"number":                true,
	"boolean":               true,
	"any":                   true,
	"json":                  true,
	"Json":                  true,
	"Record<string,any>":    true,
	"Record<string,object>": true,
}

// BuildFactoriesImports renders deterministic sorted factory imports for a class's complex fields.
func BuildFactoriesImports(m *model.MetaModel, class model.ClassInfo) string {
	if m == nil {
		return ""
	}
	seen := make(map[string]bool)
	var factories []string

	fields := m.GetAllClassFields(class.Name)
	for _, field := range fields {
		if field.IsArray || field.IsMap || field.IsGeneric || !field.IsComplex {
			continue
		}
		if field.Type == class.Name || nonFactoryTypes[field.TsType] {
			continue
		}
		if ci := m.FindClass(field.Type); ci != nil && !ci.IsGeneric {
			fn := "New" + field.Type
			if !seen[fn] {
				seen[fn] = true
				factories = append(factories, fn)
			}
		}
	}
	if len(factories) == 0 {
		return ""
	}
	sort.Strings(factories)
	return fmt.Sprintf("import { %s } from '.';\n", strings.Join(factories, ", "))
}

// BuildGenericsParam renders the generic type parameter list for a class (e.g. "<K,T>").
func BuildGenericsParam(class model.ClassInfo) string {
	if !class.IsGeneric || len(class.GenericTypes) == 0 {
		return ""
	}
	list := make([]string, 0, len(class.GenericTypes))
	for _, kv := range class.GenericTypes {
		list = append(list, kv.Key)
	}
	return "<" + strings.Join(list, ",") + ">"
}

// BuildNewInstance renders the factory function New<ClassName>() for non-generic classes.
func BuildNewInstance(m *model.MetaModel, class model.ClassInfo) string {
	if class.IsGeneric || m == nil {
		return ""
	}

	var b strings.Builder
	fmt.Fprintf(&b, "export function New%s() : %s {\n", class.Name, class.Name)
	fmt.Fprintf(&b, "\tlet result : %s = new %s();\n", class.Name, class.Name)

	fields := m.GetAllClassFields(class.Name)
	for _, field := range fields {
		if field.IsArray {
			fmt.Fprintf(&b, "\tresult.%s = [];\n", field.Json)
		} else if len(field.DefaultValue) > 0 {
			fmt.Fprintf(&b, "\tresult.%s = %s;\n", field.Json, field.DefaultValue)
		}
	}

	b.WriteString("\treturn result;\n")
	b.WriteString("}")
	return b.String()
}

// BuildMethodContent generates the TypeScript body for a REST service method.
// Query parameter values are wrapped in encodeURIComponent(String(...)).
// Path parameter placeholders remain unencoded ${param} to avoid proxy issues with ID segments.
func BuildMethodContent(methodInfo model.MethodInfo) string {
	url := methodInfo.Path
	if url == "/" {
		url = ""
	}
	queryParamArg := ""
	var content strings.Builder
	bodyParam := ", ''"
	var queryParam strings.Builder

	if methodInfo.BodyParam != nil {
		bodyParam = fmt.Sprintf(", typeof %s === 'object' ? JSON.stringify(%s) : %s",
			methodInfo.BodyParam.Json,
			methodInfo.BodyParam.Json,
			methodInfo.BodyParam.Json)
	}

	for _, param := range methodInfo.PathParams {
		url = strings.ReplaceAll(
			url,
			fmt.Sprintf("{%s}", param.Json),
			"${"+param.Json+"}",
		)
	}

	for _, param := range methodInfo.QueryParams {
		fmt.Fprintf(&queryParam,
			"    if (%s != null) { params.push(`%s=${encodeURIComponent(String(%s))}`); }\n",
			param.Json,
			param.Json,
			param.Json)
	}

	if queryParam.Len() > 0 {
		content.WriteString("const params = [];\n")
		content.WriteString(queryParam.String())
		content.WriteString("\n\t\t")
		queryParamArg = ", ...params"
	}

	if methodInfo.Method == "GET" || methodInfo.Method == "DELETE" {
		bodyParam = ""
	}

	urlSuffix := url
	if urlSuffix == "/" {
		urlSuffix = ""
	}

	// File upload URL helper method
	if methodInfo.IsFileUpload {
		return content.String() + fmt.Sprintf("return `${this.baseUrl}%s`;", urlSuffix)
	}

	returnType := methodInfo.GetTsReturnType()
	functionLine := fmt.Sprintf(
		"return this.rest.%s<%s>(`${this.baseUrl}%s`%s%s);",
		strings.ToLower(methodInfo.Method),
		returnType,
		urlSuffix,
		bodyParam,
		queryParamArg,
	)

	// If the response is a stream, apply http.download
	if methodInfo.Return != nil && methodInfo.Return.IsStream {
		fileName := methodInfo.Context
		if len(fileName) == 0 {
			fileName = "export"
		}
		functionLine = fmt.Sprintf(
			"return this.rest.download(`%s`,`${this.baseUrl}%s`%s%s);",
			EscapeTsBacktick(fileName),
			url,
			bodyParam,
			queryParamArg,
		)
	}

	// If the request is a stream, apply http.upload
	if methodInfo.StreamsRequest && methodInfo.FileParam != nil {
		functionLine = fmt.Sprintf(
			"return this.rest.upload(%s,`${this.baseUrl}%s`%s);",
			methodInfo.FileParam.Json,
			url,
			queryParamArg,
		)
	}

	return content.String() + functionLine
}

// BuildMethodParams renders the TypeScript parameter list for a service method.
func BuildMethodParams(methodInfo model.MethodInfo, flagEnums map[string]bool) string {
	var parts []string

	if methodInfo.FileParam != nil {
		parts = append(parts, fmt.Sprintf("%s: %s", methodInfo.FileParam.Json, ResolveTsType(methodInfo.FileParam.Type, flagEnums)))
	}
	for _, param := range methodInfo.PathParams {
		tsType := ResolveTsType(param.Type, flagEnums)
		if param.IsArray {
			tsType += "[]"
		}
		parts = append(parts, fmt.Sprintf("%s?: %s", param.Json, tsType))
	}
	for _, param := range methodInfo.QueryParams {
		tsType := ResolveTsType(param.Type, flagEnums)
		if param.IsArray {
			tsType += "[]"
		}
		parts = append(parts, fmt.Sprintf("%s?: %s", param.Json, tsType))
	}
	if methodInfo.BodyParam != nil {
		tsType := ResolveTsType(methodInfo.BodyParam.Type, flagEnums)
		if methodInfo.BodyParam.IsArray {
			tsType += "[]"
		}
		parts = append(parts, fmt.Sprintf("%s?: %s", methodInfo.BodyParam.Json, tsType))
	}

	return strings.Join(parts, ", ")
}

// BuildServiceImports renders deterministic sorted import statements for a service's model dependencies.
func BuildServiceImports(service model.ServiceInfo) string {
	if len(service.Dependencies) == 0 {
		return ""
	}
	names := make([]string, 0, len(service.Dependencies))
	for className := range service.Dependencies {
		if className == "" {
			continue
		}
		names = append(names, className)
	}
	sort.Strings(names)

	var b strings.Builder
	for _, className := range names {
		fmt.Fprintf(&b, "import { %s } from '../model';\n", className)
	}
	return b.String()
}
