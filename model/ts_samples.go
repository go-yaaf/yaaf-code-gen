package model

import (
	"encoding/json"
	"fmt"
	"math/rand/v2"
	"strings"

	"github.com/go-yaaf/yaaf-common/entity"
)

// CreateClassInfoSample creates a sample JSON representation of a class
// instance based on its fields, using a random value per field type.
// Nested classes and enums are resolved via the meta-model; arrays get 2
// sample entries and maps/Json get 2 sample key-value pairs.
func CreateClassInfoSample(m *MetaModel, c *ClassInfo) string {
	return renderJSON(buildClass(m, c, map[string]bool{}), 0)
}

// jsonObject is an order-preserving JSON object (map[string]any sorts keys).
type jsonObject struct {
	keys []string
	vals []any
}

func (o *jsonObject) add(k string, v any) {
	o.keys = append(o.keys, k)
	o.vals = append(o.vals, v)
}

// buildClass builds a value tree for a class. seen guards against reference cycles.
func buildClass(m *MetaModel, c *ClassInfo, seen map[string]bool) any {
	if c == nil || seen[c.Name] {
		return &jsonObject{}
	}
	fields := c.Fields
	if m != nil && c.BaseClass != "" {
		fields = m.GetAllClassFields(c.Name)
	}
	if len(fields) == 0 {
		return &jsonObject{}
	}

	seen[c.Name] = true
	defer delete(seen, c.Name)

	obj := &jsonObject{}
	for _, fi := range fields {
		key := fi.Json
		if key == "" {
			key = fi.TsName
		}
		obj.add(key, buildField(m, fi, seen))
	}
	return obj
}

// buildField resolves a field's value, honoring array (2 entries) and map wrappers.
func buildField(m *MetaModel, fi *FieldInfo, seen map[string]bool) any {
	if fi.IsMap {
		o := &jsonObject{}
		o.add(fmt.Sprintf("%s_0", randomWord(fi.Name)), buildElem(m, fi, seen))
		o.add(fmt.Sprintf("%s_1", randomWord(fi.Name)), buildElem(m, fi, seen))
		return o
	}
	if fi.IsArray {
		return []any{buildElem(m, fi, seen), buildElem(m, fi, seen)}
	}
	return buildElem(m, fi, seen)
}

// buildElem builds a single value for the field's (element) type.
func buildElem(m *MetaModel, fi *FieldInfo, seen map[string]bool) any {
	base := strings.TrimPrefix(fi.Type, "[]")

	// Timestamp serializes as epoch-millis number.
	if base == "Timestamp" {
		return 1700000000000 + rand.Int64N(1_000_000_000)
	}

	if m != nil {
		if e := m.GetEnum(base); e != nil {
			return enumSample(e)
		}
		if ci := m.FindClass(base); ci != nil {
			return buildClass(m, ci, seen)
		}
	}

	ts := fi.TsType
	if ts == "" {
		ts = GetTsType(base)
	}
	switch ts {
	case "string":
		return randomWord(fi.Name)
	case "number":
		return rand.IntN(1000)
	case "boolean":
		return rand.IntN(2) == 0
	case "File":
		return ""
	case "any", "Json", "Record<string,any>", "Record<string,object>":
		// Untyped map / Json object — a couple of arbitrary pairs.
		o := &jsonObject{}
		o.add("key_0", randomWord(fi.Name))
		o.add("key_1", rand.IntN(1000))
		return o
	default:
		// Unknown complex type with no meta-model to resolve — empty object.
		return &jsonObject{}
	}
}

// buildEntityResponse builds EntityResponse class
func buildEntityResponse(m *MetaModel, c *ClassInfo) any {
	obj := &jsonObject{}
	obj.add("code", 0)
	obj.add("entity", buildClass(m, c, map[string]bool{}))
	return obj
}

// buildEntitiesResponse builds EntitiesResponse class
func buildEntitiesResponse(m *MetaModel, c *ClassInfo) any {
	obj := &jsonObject{}
	obj.add("code", 0)
	obj.add("page", 1)
	obj.add("size", 100)
	obj.add("pages", 1)
	obj.add("total", 2)

	list := []any{
		buildClass(m, c, map[string]bool{}),
		buildClass(m, c, map[string]bool{}),
	}

	obj.add("list", list)
	return obj
}

// enumSample returns a random enum value (its numeric value, as serialized).
func enumSample(e *EnumInfo) any {
	if len(e.Values) == 0 {
		return 0
	}
	return e.Values[rand.IntN(len(e.Values))].Value
}

var sampleWords = []string{"alpha", "bravo", "charlie", "delta", "echo", "foxtrot", "golf", "hotel", "india", "juliett", "kilo", "lima", "mike", "november", "oscar", "papa", "quebec", "romeo", "sierra", "tango", "uniform", "victor", "whiskey", "xray", "yankee", "zulu"}

func randomWord(name string) string {
	n := strings.ToLower(name)
	if strings.HasSuffix(n, "id") || strings.HasSuffix(n, "key") {
		return entity.GUID()
	}
	if strings.HasSuffix(n, "code") {
		return "0"
	}
	if strings.HasSuffix(n, "error") {
		return ""
	}
	if strings.HasSuffix(n, "email") {
		return fmt.Sprintf("%s@%s.com", sampleWords[rand.IntN(len(sampleWords))], sampleWords[rand.IntN(len(sampleWords))])
	}
	return sampleWords[rand.IntN(len(sampleWords))]
}

// renderJSON pretty-prints the value tree, preserving object key order.
func renderJSON(v any, level int) string {
	switch t := v.(type) {
	case *jsonObject:
		if len(t.keys) == 0 {
			return "{}"
		}
		pad := strings.Repeat("  ", level+1)
		end := strings.Repeat("  ", level)
		lines := make([]string, 0, len(t.keys))
		for i, k := range t.keys {
			kb, _ := json.Marshal(k)
			lines = append(lines, fmt.Sprintf("%s%s: %s", pad, kb, renderJSON(t.vals[i], level+1)))
		}
		return "{\n" + strings.Join(lines, ",\n") + "\n" + end + "}"
	case []any:
		if len(t) == 0 {
			return "[]"
		}
		pad := strings.Repeat("  ", level+1)
		end := strings.Repeat("  ", level)
		lines := make([]string, 0, len(t))
		for _, e := range t {
			lines = append(lines, pad+renderJSON(e, level+1))
		}
		return "[\n" + strings.Join(lines, ",\n") + "\n" + end + "]"
	default:
		b, _ := json.Marshal(v)
		return string(b)
	}
}

// CreateMethodResponseSample creates a sample JSON representation of a method
// response based on its return type.
func CreateMethodResponseSample(m *MetaModel, c *MethodInfo) string {
	if c == nil {
		return ""
	}
	if c.ReturnClass == "StreamContent" {
		return "Binary stream of byte array (file download or image)"
	}
	if m == nil {
		return c.ReturnClass
	}

	if resp := m.FindClass(c.ReturnClass); resp != nil {
		return renderJSON(buildClass(m, resp, map[string]bool{}), 0)
	}

	getGenericTypeClass := func(node *TypeNode) *ClassInfo {
		if node == nil || len(node.Args) == 0 {
			return nil
		}
		return m.FindClass(node.Args[0].Name)
	}

	if strings.HasPrefix(c.ReturnClass, "EntityResponse") {
		if ci := getGenericTypeClass(c.ReturnType); ci != nil {
			return renderJSON(buildEntityResponse(m, ci), 0)
		}
		return c.ReturnClass
	}
	if strings.HasPrefix(c.ReturnClass, "EntitiesResponse") {
		if ci := getGenericTypeClass(c.ReturnType); ci != nil {
			return renderJSON(buildEntitiesResponse(m, ci), 0)
		}
		return c.ReturnClass
	}
	return c.ReturnClass
}

// CreateMethodRequestSample creates a sample HTTP request representation for a method.
func CreateMethodRequestSample(m *MetaModel, c *MethodInfo) string {
	if c == nil {
		return ""
	}

	var sb strings.Builder
	fmt.Fprintf(&sb, "[%s] https://path/to/api/v1%s\n", c.Method, c.FullPath())
	sb.WriteString("\t-H \"Content-Type: application/json\"\n")
	sb.WriteString("\t-H \"X-API-KEY: {{your-api-key}}\"\n")
	sb.WriteString("\t-H \"X-ACCESS-TOKEN: {{your-access-token}}\"\n")

	if c.BodyParam != nil {
		bodyType := strings.TrimPrefix(strings.TrimSpace(c.BodyParam.Type), "[]")
		if m != nil {
			if ci := m.FindClass(bodyType); ci != nil {
				bodyType = renderJSON(buildClass(m, ci, map[string]bool{}), 0)
			}
		}

		if c.BodyParam.IsArray {
			fmt.Fprintf(&sb, "[\n%s\n]\n", bodyType)
		} else {
			fmt.Fprintf(&sb, "%s\n", bodyType)
		}
	}

	return sb.String()
}
