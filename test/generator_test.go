package test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	generator "github.com/go-yaaf/yaaf-code-gen"
	"github.com/go-yaaf/yaaf-code-gen/model"
	"github.com/go-yaaf/yaaf-code-gen/parser"
	"github.com/go-yaaf/yaaf-code-gen/processor_html"
	"github.com/go-yaaf/yaaf-code-gen/processor_ng"
	"github.com/go-yaaf/yaaf-code-gen/processor_ts"
)

func TestModelCloneIsDeepAndDoesNotDuplicate(t *testing.T) {
	ci := model.NewClassInfo("Order", "Order doc")
	ci.AddHeader("X-Test: 1")
	ci.AddField("Id", "string", "id doc")
	ci.AddField("Total", "float64", "total doc")
	ci.GenericTypes = append(ci.GenericTypes, model.StringKeyValue{Key: "T", Value: "any"})
	ci.Dependencies["Item"] = ""

	cloned := ci.Clone()
	require.Len(t, ci.Fields, 2)
	require.Len(t, cloned.Fields, 2)
	require.Len(t, ci.Docs, 1)
	require.Len(t, cloned.Docs, 1)
	require.Len(t, ci.GenericTypes, 1)
	require.Len(t, cloned.GenericTypes, 1)

	cloned.Fields[0].Name = "Mutated"
	cloned.Docs[0] = "Changed"
	cloned.Dependencies["Extra"] = ""
	assert.Equal(t, "Id", ci.Fields[0].Name)
	assert.Equal(t, "Order doc", ci.Docs[0])
	assert.NotContains(t, ci.Dependencies, "Extra")

	// Enum clone
	ei := model.NewEnumInfo("State", "state doc")
	ev := model.NewEnumValueInfo("Open", "open doc")
	ev.Value = 1
	ei.AddValue(ev)
	eiClone := ei.Clone()
	require.Len(t, ei.Values, 1)
	require.Len(t, eiClone.Values, 1)
	eiClone.Values[0].Name = "Closed"
	assert.Equal(t, "Open", ei.Values[0].Name)

	// Service clone
	si := model.NewServiceInfo("OrdersService", "svc doc")
	mi := si.NewMethodInfo("Get")
	mi.AddPathParam("id | string | order id")
	mi.AddQueryParam("include | []string | fields")
	mi.SetReturnType("Order")
	si.Methods = append(si.Methods, mi)
	siClone := si.Clone()
	require.Len(t, si.Methods, 1)
	require.Len(t, siClone.Methods, 1)
	require.Len(t, si.Methods[0].PathParams, 1)
	require.Len(t, siClone.Methods[0].PathParams, 1)
	siClone.Methods[0].PathParams[0].Name = "other"
	assert.Equal(t, "id", si.Methods[0].PathParams[0].Name)
}

func TestGetTsType(t *testing.T) {
	cases := map[string]string{
		"":                                      "",
		"string":                                "string",
		"int":                                   "number",
		"int8":                                  "number",
		"int16":                                 "number",
		"uint8":                                 "number",
		"uint16":                                "number",
		"byte":                                  "number",
		"rune":                                  "number",
		"bool":                                  "boolean",
		"Json":                                  "Record<string,any>",
		"[]string":                              "string[]",
		"[]int64":                               "number[]",
		"[]":                                    "any[]",
		"map[string]User":                       "Record<string,User>",
		"map[string][]int":                      "Record<string,number[]>",
		"Tuple[string, int]":                    "Tuple<string, number>",
		"EntityResponse[Tuple[string, int64]]":  "EntityResponse<Tuple<string, number>>",
		"EntityResponse<Tuple<string, float64>>": "EntityResponse<Tuple<string, number>>",
		"Malformed[Type":                        "Malformed[Type",
	}
	for in, want := range cases {
		assert.Equal(t, want, model.GetTsType(in), "input=%q", in)
	}
}

func TestGenericsParserUTF8AndMaxDepth(t *testing.T) {
	node := model.NewTypeNode("Envelope<αβγ<string, int>>")
	require.NotNil(t, node)
	assert.Equal(t, "Envelope", node.Name)
	require.Len(t, node.Args, 1)
	assert.Equal(t, "αβγ", node.Args[0].Name)

	// Exceeding max nesting depth must return nil rather than overflowing the stack.
	deep := strings.Repeat("Wrap<", 80) + "int" + strings.Repeat(">", 80)
	assert.Nil(t, model.NewTypeNode(deep))
}

func TestFillDependenciesAndAliases(t *testing.T) {
	m := model.NewMetaModel()
	m.AddAlias("model", "OrderAlias", "Order")
	m.AddAlias("model", "ItemAlias", "Item")

	order := model.NewClassInfo("Order")
	order.PackageFullName = "model"
	order.AddField("Parent", "Order")            // self-reference: must NOT become self-import
	order.AddField("Meta", "map[string]Item")    // map value dep
	order.AddField("Tags", "[]Tag")              // slice dep
	order.GetField("Parent").TsType = "Order"
	order.GetField("Meta").TsType = "Record<string,Item>"
	order.GetField("Tags").TsType = "Tag"
	m.AddClassInfo(order)

	svc := model.NewServiceInfo("OrderService")
	svc.PackageFullName = "model"
	m1 := svc.NewMethodInfo("Ping") // nil ReturnType must NOT abort scanning m2
	m1.SetAction("POST   /ping")
	assert.Equal(t, "POST", m1.Method)
	assert.Equal(t, "/ping", m1.Path)

	m2 := svc.NewMethodInfo("Get")
	m2.SetAction("GET /get")
	m2.SetReturnType("EntityResponse<Tuple<OrderAlias, ItemAlias>>")
	m2.AddBodyParam("items | []Item | items list")
	assert.True(t, m2.BodyParam.IsArray)

	m3 := svc.NewMethodInfo("Download")
	m3.SetAction("GET /download")
	// Calling SetReturnType("StreamContent") with nil Return must not panic.
	m3.SetReturnType("StreamContent")
	require.NotNil(t, m3.Return)
	assert.True(t, m3.Return.IsStream)

	svc.Methods = append(svc.Methods, m1, m2, m3)
	m.AddServiceInfo(svc)

	m.ReplaceAliases()
	m.FillDependencies()

	assert.Equal(t, "EntityResponse<Tuple<Order, Item>>", m2.ReturnClass)
	assert.NotContains(t, order.Dependencies, "Order")
	assert.Contains(t, order.Dependencies, "Item")
	assert.Contains(t, order.Dependencies, "Tag")
	assert.Contains(t, svc.Dependencies, "Order")
	assert.Contains(t, svc.Dependencies, "Item")
}

func TestGetAllClassFieldsCycleAndDefaults(t *testing.T) {
	m := model.NewMetaModel()

	a := model.NewClassInfo("A")
	a.BaseClass = "B"
	a.AddField("Props", "Json")
	a.GetField("Props").TsType = "Record<string,any>"
	m.AddClassInfo(a)

	b := model.NewClassInfo("B")
	b.BaseClass = "A" // circular inheritance
	b.AddField("Name", "string")
	b.GetField("Name").TsType = "string"
	m.AddClassInfo(b)

	fields := m.GetAllClassFields("A")
	require.Len(t, fields, 2)
	assert.Equal(t, "''", fields[0].DefaultValue)
	assert.Equal(t, "{}", fields[1].DefaultValue)
}

func TestSamplesInheritedAndNilGuards(t *testing.T) {
	m := model.NewMetaModel()
	base := model.NewClassInfo("Base")
	base.AddField("Id", "string")
	m.AddClassInfo(base)

	child := model.NewClassInfo("Child")
	child.BaseClass = "Base"
	m.AddClassInfo(child)

	out := model.CreateClassInfoSample(m, child)
	var parsed map[string]any
	require.NoError(t, json.Unmarshal([]byte(out), &parsed))
	assert.Contains(t, parsed, "id")

	assert.Equal(t, "", model.CreateMethodResponseSample(m, nil))
	assert.Equal(t, "", model.CreateMethodRequestSample(m, nil))

	mi := &model.MethodInfo{Method: "POST", ServicePath: "/v1", Path: "/items"}
	mi.AddBodyParam("items | []Child | list")
	req := model.CreateMethodRequestSample(m, mi)
	assert.Contains(t, req, `"id":`)
	assert.Contains(t, req, "[")

	mi.ReturnClass = "EntityResponse<Child>"
	mi.ReturnType = nil
	assert.Equal(t, "EntityResponse<Child>", model.CreateMethodResponseSample(m, mi))
}

func TestParserFeaturesAndOrdering(t *testing.T) {
	dir := t.TempDir()
	// Write enum values BEFORE enum, and service method BEFORE service, plus grouped types and complex fields.
	src := `package sample

/*
@EnumValuesFor:StatusCode
*/
type statusValues struct {
	// Active user
	Active int ` + "`value:\"1\" label:\"Active\"`" + `
	/* Inactive user */
	Inactive int ` + "`value:2`" + `
}

// @EnumValuesFor:BadValues
type BadValues string

type (
	// @Enum
	StatusCode int

	// @Entity:users
	// User entity
	User struct {
		BaseEntity
		FirstName, LastName string
		Email               string            ` + "`json:\"email_addr,omitempty\" db:\"email\"`" + `
		Ignored             string            ` + "`json:\"-\"`" + `
		Meta                map[string]any    ` + "`json:\"meta\"`" + `
		Extra               interface{}       ` + "`json:\"extra\"`" + `
		Address             *Address          ` + "`json:\"address\"`" + `
		Pair                Tuple[string, int] ` + "`json:\"pair\"`" + `
	}

	// @Data
	Address struct {
		City string ` + "`json:\"city\"`" + `
	}

	// @Data
	Tuple[K any, V comparable] struct {
		Key   K
		Value V
	}

	// @Alias:User
	UserAlias = User
)

// List returns users
// @Http: GET /list
// @QueryParam: search | string | search filter
// @Return: EntitiesResponse<UserAlias>
func (s UserEndpoint) List() {}

// Download exports users
// @Http: GET /export
// @Context: users.csv
// @Return: StreamContent
func (s *UserEndpoint) Download() {}

// Upload imports users
// @Http: POST /upload
// @Upload: getUploadUrl
// @FileParam: file | File | upload file
func (s *UserEndpoint) Upload() {}

// @Service: UserService
// @Path: /api/v1/users
// @ResourceGroup: Users
type UserEndpoint struct{}
`
	filePath := filepath.Join(dir, "sample.go")
	require.NoError(t, os.WriteFile(filePath, []byte(src), 0o600))

	m := model.NewMetaModel()
	p := parser.NewFileParser(m, nil)
	require.NoError(t, p.ParseFile(filePath))
	m.ReplaceAliases()
	m.FillDependencies()

	st := m.GetEnum("StatusCode")
	require.NotNil(t, st)
	require.Len(t, st.Values, 2)
	assert.Equal(t, 1, st.Values[0].Value)
	assert.Equal(t, 2, st.Values[1].Value)
	assert.Equal(t, []string{"Inactive user"}, st.Values[1].Docs)

	user := m.FindClass("User")
	require.NotNil(t, user)
	require.NotNil(t, user.GetField("FirstName"))
	require.NotNil(t, user.GetField("LastName"))
	assert.Equal(t, "email_addr", user.GetField("Email").Json)
	assert.Equal(t, "Record<string,any>", user.GetField("Meta").TsType)
	assert.Equal(t, "any", user.GetField("Extra").TsType)
	assert.Equal(t, "Address", user.GetField("Address").Type)
	assert.Equal(t, "Tuple<string, number>", user.GetField("Pair").TsType)

	svc := m.GetService("UserEndpoint")
	require.NotNil(t, svc)
	assert.Equal(t, "UserService", svc.TsName)
	require.Len(t, svc.Methods, 3)
	assert.Equal(t, "/api/v1/users", svc.Methods[0].ServicePath)
	assert.Equal(t, "EntitiesResponse<User>", svc.Methods[0].ReturnClass)
	assert.True(t, svc.Methods[1].Return.IsStream)
	assert.True(t, svc.Methods[2].IsFileUpload)
	assert.Equal(t, "getUploadUrl", svc.Methods[2].Name)
}

func TestEndToEndCodeAndApiGeneratorsAndDeterminism(t *testing.T) {
	srcDir := t.TempDir()
	src := `package demo

// @Enum
type RoleCode int

// @EnumValuesFor:RoleCode
type roleCodeValues struct {
	// Admin role
	ADMIN int ` + "`value:\"1\"`" + `
	// User role
	USER int ` + "`value:\"2\"`" + `
}

// @Data
type Account struct {
	Id    string ` + "`json:\"id\"`" + `
	Email string ` + "`json:\"email\"`" + `
	Role  RoleCode ` + "`json:\"role\"`" + `
	Props map[string]any ` + "`json:\"props\"`" + `
}

// @Service: AccountService
// @Path: /api/accounts
// @ResourceGroup: Accounts
type AccountEndPoint struct{}

// Search accounts
// @Http: GET /search
// @QueryParam: email | string | email filter
// @Return: EntitiesResponse<Account>
func (e *AccountEndPoint) Search() {}

// Export accounts
// @Http: GET /export
// @Context: accounts.csv
// @Return: StreamContent
func (e *AccountEndPoint) Export() {}

// Get upload URL
// @Http: POST /upload
// @Upload: getUploadUrl
// @FileParam: file | File | file to upload
func (e *AccountEndPoint) Upload() {}

// Ping service (no return type)
// @Http: POST /ping
func (e *AccountEndPoint) Ping() {}
`
	require.NoError(t, os.WriteFile(filepath.Join(srcDir, "demo.go"), []byte(src), 0o600))

	// Axios generator with mixed-case platform name
	axiosOut1 := t.TempDir()
	axiosOut2 := t.TempDir()
	require.NoError(t, generator.NewCodeGenerator().
		WithSourceFolder(srcDir, "demo").
		WithTargetFolder(axiosOut1).
		WithTargetPlatform("Axios").
		Process())
	require.NoError(t, generator.NewCodeGenerator().
		WithSourceFolder(srcDir, "demo").
		WithTargetFolder(axiosOut2).
		WithTargetPlatform("axios").
		Process())

	svc1, err := os.ReadFile(filepath.Join(axiosOut1, "services", "AccountService.ts"))
	require.NoError(t, err)
	svc2, err := os.ReadFile(filepath.Join(axiosOut2, "services", "AccountService.ts"))
	require.NoError(t, err)
	assert.Equal(t, string(svc1), string(svc2), "generated TS should be deterministic")
	assert.Contains(t, string(svc1), "encodeURIComponent(String(email))")
	assert.Contains(t, string(svc1), "this.rest.download(`accounts.csv`")
	assert.Contains(t, string(svc1), "getUploadUrl(file: File)")
	assert.Contains(t, string(svc1), "this.rest.post<void>")

	idxBytes, err := os.ReadFile(filepath.Join(axiosOut1, "model", "index.ts"))
	require.NoError(t, err)
	assert.Contains(t, string(idxBytes), "export * from './Account';")
	assert.Contains(t, string(idxBytes), "export * from './RoleCode';")

	clientBytes, err := os.ReadFile(filepath.Join(axiosOut1, "pulse-client.ts"))
	require.NoError(t, err)
	assert.Contains(t, string(clientBytes), "AccountService")

	// Angular generator with mixed-case platform name
	ngOut := t.TempDir()
	require.NoError(t, generator.NewCodeGenerator().
		WithSourceFolder(srcDir, "demo").
		WithTargetFolder(ngOut).
		WithTargetPlatform("Angular").
		Process())
	ngSvc, err := os.ReadFile(filepath.Join(ngOut, "services", "AccountService.ts"))
	require.NoError(t, err)
	assert.Contains(t, string(ngSvc), "@Injectable")
	assert.Contains(t, string(ngSvc), "encodeURIComponent(String(email))")

	// HTML API doc generator
	htmlOut := t.TempDir()
	require.NoError(t, generator.NewApiGenerator().
		WithSourceFolder(srcDir, "demo").
		WithTargetFolder(htmlOut).
		WithApiName("Demo API").
		WithApiVersion("v1.0.0").
		Process())

	typesHTML, err := os.ReadFile(filepath.Join(htmlOut, "types.html"))
	require.NoError(t, err)
	assert.NotContains(t, string(typesHTML), "Hello World")
	assert.NotContains(t, string(typesHTML), "window.open")

	accHTML, err := os.ReadFile(filepath.Join(htmlOut, "type_Account.html"))
	require.NoError(t, err)
	assert.NotContains(t, string(accHTML), "</span></a>")
	assert.NotContains(t, string(accHTML), ">string</a>")

	indexHTML, err := os.ReadFile(filepath.Join(htmlOut, "index.html"))
	require.NoError(t, err)
	assert.Contains(t, string(indexHTML), "All errors are represented")

	cssBytes, err := os.ReadFile(filepath.Join(htmlOut, "styles.css"))
	require.NoError(t, err)
	assert.Greater(t, len(cssBytes), 1000)
}

func TestProcessorsRejectTraversalNames(t *testing.T) {
	m := model.NewMetaModel()
	badSvc := model.NewServiceInfo("../../escape_svc")
	badSvc.TsName = "../../escape_svc"
	m.AddServiceInfo(badSvc)

	badClass := model.NewClassInfo("..")
	m.AddClassInfo(badClass)

	badEnum := model.NewEnumInfo(".")
	m.AddEnumInfo(badEnum)

	out := t.TempDir()
	require.NoError(t, processor_ts.NewTsProcessor(m, out).Start())
	require.NoError(t, processor_ng.NewTsProcessor(m, out).Start())
	require.NoError(t, processor_html.NewHtmlProcessor(m, out, "Test", "v1").Start())

	// Ensure nothing escaped to the parent of out.
	_, err := os.Stat(filepath.Join(filepath.Dir(out), "escape_svc.ts"))
	assert.True(t, os.IsNotExist(err))
	_, err = os.Stat(filepath.Join(filepath.Dir(out), "service_escape_svc.html"))
	assert.True(t, os.IsNotExist(err))
}

func TestConcurrentGenerationRaceFree(t *testing.T) {
	srcDir := t.TempDir()
	src := `package conc
// @Data
type Item struct {
	Id string ` + "`json:\"id\"`" + `
}
// @Service: ItemService
// @Path: /items
type ItemEndPoint struct{}
// Get item
// @Http: GET /{id}
// @PathParam: id | string | item id
// @Return: Item
func (e *ItemEndPoint) Get() {}
`
	require.NoError(t, os.WriteFile(filepath.Join(srcDir, "conc.go"), []byte(src), 0o600))

	var wg sync.WaitGroup
	errs := make(chan error, 6)
	for i := 0; i < 2; i++ {
		wg.Add(3)
		go func() {
			defer wg.Done()
			errs <- generator.NewCodeGenerator().
				WithSourceFolder(srcDir, "conc").
				WithTargetFolder(t.TempDir()).
				WithTargetPlatform("axios").
				Process()
		}()
		go func() {
			defer wg.Done()
			errs <- generator.NewCodeGenerator().
				WithSourceFolder(srcDir, "conc").
				WithTargetFolder(t.TempDir()).
				WithTargetPlatform("angular").
				Process()
		}()
		go func() {
			defer wg.Done()
			errs <- generator.NewApiGenerator().
				WithSourceFolder(srcDir, "conc").
				WithTargetFolder(t.TempDir()).
				WithApiName("Conc").
				WithApiVersion("v1").
				Process()
		}()
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		require.NoError(t, err)
	}
}
