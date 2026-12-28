package model

import (
	"fmt"
	"strings"
)

var tsTypes = map[string]string{
	"double":        "number",
	"float":         "number",
	"float32":       "number",
	"float64":       "number",
	"int":           "number",
	"int8":          "number",
	"int16":         "number",
	"int32":         "number",
	"int64":         "number",
	"uint":          "number",
	"uint8":         "number",
	"uint16":        "number",
	"uint32":        "number",
	"uint64":        "number",
	"byte":          "number",
	"rune":          "number",
	"sint":          "number",
	"sint32":        "number",
	"sint64":        "number",
	"fixed32":       "number",
	"fixed64":       "number",
	"sfixed32":      "number",
	"sfixed64":      "number",
	"bool":          "boolean",
	"string":        "string",
	"bytes":         "File",
	"any":           "any",
	"Timestamp":     "number",
	"Json":          "Record<string,any>",
	"StreamContent": "File",
}

var nativeTsValues = buildNativeTsValues()

func buildNativeTsValues() map[string]bool {
	m := make(map[string]bool, len(tsTypes))
	for _, v := range tsTypes {
		m[v] = true
	}
	m["Record<string,object>"] = true
	return m
}

// IsPrimitiveType reports whether goType is a known primitive/built-in Go type.
func IsPrimitiveType(goType string) bool {
	_, ok := tsTypes[goType]
	return ok
}

// GetTsType - convert variable types to known TypeScript types
func GetTsType(pType string) string {
	pType = strings.TrimSpace(pType)
	if pType == "" {
		return ""
	}

	// Handle slice / array prefix
	if strings.HasPrefix(pType, "[]") {
		inner := GetTsType(pType[2:])
		if inner == "" {
			return "any[]"
		}
		return inner + "[]"
	}

	// Handle Go maps: map[K]V
	if strings.HasPrefix(pType, "map[") {
		start := strings.IndexByte(pType, '[')
		end := findMatchingDelimiter(pType, start, '[', ']')
		if start >= 0 && end > start {
			k := GetTsType(pType[start+1 : end])
			v := GetTsType(pType[end+1:])
			return fmt.Sprintf("Record<%s,%s>", k, v)
		}
		return pType
	}

	// Handle bracketed generics: Outer[Arg1, Arg2]
	if start := strings.IndexByte(pType, '['); start > 0 {
		end := findMatchingDelimiter(pType, start, '[', ']')
		if end > start {
			return formatGenericTsType(pType[:start], pType[start+1:end])
		}
		return pType
	}

	// Handle angle-bracketed generics: Outer<Arg1, Arg2>
	if start := strings.IndexByte(pType, '<'); start > 0 {
		end := findMatchingDelimiter(pType, start, '<', '>')
		if end > start {
			return formatGenericTsType(pType[:start], pType[start+1:end])
		}
		return pType
	}

	if mapped, ok := tsTypes[pType]; ok {
		return mapped
	}
	return pType
}

func formatGenericTsType(outer, argsRaw string) string {
	outerTs := GetTsType(outer)
	args := splitTopLevelArgs(argsRaw)
	tsArgs := make([]string, 0, len(args))
	for _, arg := range args {
		arg = strings.TrimSpace(arg)
		if arg == "" {
			continue
		}
		tsArgs = append(tsArgs, GetTsType(arg))
	}
	return fmt.Sprintf("%s<%s>", outerTs, strings.Join(tsArgs, ", "))
}

// findMatchingDelimiter finds the index of the closing delimiter matching the
// opening delimiter at index start, respecting nested pairs. Returns -1 if not found.
func findMatchingDelimiter(s string, start int, open, close byte) int {
	if start < 0 || start >= len(s) || s[start] != open {
		return -1
	}
	depth := 0
	for i := start; i < len(s); i++ {
		switch s[i] {
		case open:
			depth++
		case close:
			depth--
			if depth == 0 {
				return i
			}
		}
	}
	return -1
}

// splitTopLevelArgs splits a comma-separated generic argument list at depth 0.
func splitTopLevelArgs(s string) []string {
	var parts []string
	depth := 0
	start := 0
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case '[', '<':
			depth++
		case ']', '>':
			if depth > 0 {
				depth--
			}
		case ',':
			if depth == 0 {
				parts = append(parts, s[start:i])
				start = i + 1
			}
		}
	}
	parts = append(parts, s[start:])
	return parts
}

// Check if the provided tsType is in the list of primitive types
func isNativeType(tsType string) (isNative bool, arr string) {
	tsType = strings.TrimSpace(tsType)
	if strings.HasPrefix(tsType, "[]") {
		tsType = strings.TrimSpace(tsType[2:])
		arr = "[]"
	}

	if _, ok := tsTypes[tsType]; ok {
		return true, arr
	}
	if nativeTsValues[tsType] {
		return true, arr
	}
	if strings.HasPrefix(tsType, "Map<") || strings.HasPrefix(tsType, "Record<") {
		return true, arr
	}
	if strings.ToLower(tsType) == "streamcontent" {
		return true, arr
	}

	return false, arr
}
