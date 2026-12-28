# AGENTS.md

Guidance for coding agents working in or consuming `github.com/go-yaaf/yaaf-code-gen`.

## Overview

`yaaf-code-gen` (root package `generator`) is a Go code- and documentation-generation library. It parses annotated Go domain models and REST endpoint handlers using `go/parser` and `go/ast` into an intermediate `model.MetaModel`, then emits artifacts:

- **TypeScript client libraries** via `CodeGenerator`:
  - `angular` (default): model classes/enums (`model/*.ts`, `model/index.ts`) and Angular `@Injectable` services (`services/*.ts`, `services/index.ts`).
  - `axios`: model classes/enums (`model/*.ts`, `model/index.ts`), Axios services (`services/*.ts`, `services/index.ts`), and a client entry point (`pulse-client.ts`).
- **Static HTML API documentation** via `ApiGenerator`:
  - `index.html`, `styles.css`, `types.html`, `enums.html`, `type_*.html`, and `service_*.html` with pure-CSS navigation and generated JSON request/response examples.

## Package Layout

| Package / Path | Responsibility |
| --- | --- |
| `.` (`package generator`) | `CodeGenerator` ([code_generator.go](code_generator.go)), `ApiGenerator` ([api_generator.go](api_generator.go)), shared deterministic folder loader ([source_loader.go](source_loader.go)). |
| `parser` | `FileParser` AST and doc-comment extractor. Supports grouped `type (...)` blocks, multi-tag Go struct tags (`reflect.StructTag`), pointer/interface/multi-name/generic fields, and order-independent `@EnumValuesFor` and service methods. |
| `model` | `MetaModel`, `PackageInfo`, `ClassInfo`, `EnumInfo`, `FieldInfo`, `ServiceInfo`, `MethodInfo`, `ParamInfo`, `TypeNode`, Go→TS type conversion ([model/ts_types.go](model/ts_types.go)), recursive generic parser ([model/generics_parser.go](model/generics_parser.go)), and JSON sample builder ([model/ts_samples.go](model/ts_samples.go)). |
| `processor` | `Processor` interface, `BaseProcessor`, path-confinement helpers (`SanitizeName`, `ConfinedJoin`, `WriteConfinedFile`), thread-safe `ExtTemplates`, and shared TypeScript rendering helpers ([processor/ts_helpers.go](processor/ts_helpers.go)). |
| `processor_ts` | Axios TypeScript client generator. |
| `processor_ng` | Angular TypeScript client generator. |
| `processor_html` | HTML documentation generator (caches parsed HTML templates with `sync.Once` and writes static CSS directly). |
| `templates/docs` | Embedded HTML/CSS templates used by `processor_html`. |
| `test` | Self-contained unit, security, and end-to-end tests (`generator_test.go`, `processor_security_test.go`, `ts_samples_test.go`) plus optional external-repo tests guarded by `skipCI` / `skipIfUnavailable`. |

## Quick Usage

### Generate a TypeScript Client (`CodeGenerator`)

```go
package main

import (
	"log"

	generator "github.com/go-yaaf/yaaf-code-gen"
)

func main() {
	gen := generator.NewCodeGenerator().
		WithSourceFolder("/path/to/api/model", "model").
		WithSourceFolder("/path/to/api/rest", "services").
		WithPathFilter("/github.com/your-org/").
		WithTargetFolder("/path/to/client/src/lib").
		WithTargetPlatform("axios") // or "angular" (case-insensitive)

	// Optional: override default "enum", "class", or "service" templates
	// gen.WithClassTemplate(customTmpl, customFuncMap)

	if err := gen.Process(); err != nil {
		log.Fatal(err)
	}
}
```

Generated TypeScript clients expect consumer-provided runtime helpers:
- `RestUtils` imported from `../../rest-utils` (and `../rest-utils` in `pulse-client.ts`).
- For Angular (`processor_ng`), `APP_CONFIG` and `AppConfig` imported from `../../config`.

### Generate HTML API Documentation (`ApiGenerator`)

```go
err := generator.NewApiGenerator().
	WithSourceFolder("/path/to/api/model", "model").
	WithSourceFolder("/path/to/api/rest", "services").
	WithPathFilter("/github.com/your-org/").
	WithTargetFolder("/path/to/docs/api").
	WithApiName("My Service API").
	WithApiVersion("v1.0.0").
	Process()
```

Note: `WithPathFilter` always allows paths containing `/yaaf-common/` (and `parser.FileParser` also allows `/yaaf-common-net/`).

## Annotation Reference

### Type Annotations

| Annotation | Meaning |
| --- | --- |
| `@Entity:<tableName>` | Struct representing a persistent entity (default group: `Entities`). |
| `@Data` | Struct representing a DTO / data type (default group: `Data Types`). |
| `@Alias:<TargetType>` | Registers a type alias resolved before dependency calculation. |
| `@Enum` | Declares an enum type. |
| `@EnumValuesFor:<EnumName>` | Struct whose fields define enum values, tagged with `` `value:"N"` `` (unquoted `` `value:N` `` fallback supported). May appear before or after `@Enum`. |
| `@Service` / `@Service:<TsName>` | Declares a REST service type (optionally setting the generated TypeScript class/file name). |
| `@Path:<uriPrefix>` | Base REST path for a `@Service`. |
| `@ResourceGroup:<group>` | Groups types or services in HTML docs navigation. |
| `@Context:<context>` | Context metadata on a type/service. |
| `@RequestHeader:<header>` | Adds a common HTTP header annotation to a service. |

### Field Annotations & Tags

| Annotation / Tag | Meaning |
| --- | --- |
| `` `json:"name,omitempty"` `` | Standard Go struct tag parsed via `reflect.StructTag` (multi-tag structs supported; `json:"-"` is ignored). |
| `@InheritFrom` | Marks the field's type as `BaseClass` and excludes the field itself. |
| `@Json:<name>` | Overrides the JSON / TypeScript property name. |
| `@Type:<tsType>` | Overrides the generated TypeScript type. |
| `@Alias:<alias>` | Records a field-level alias. |
| `@Format:<format>` | Display format hint (defaults: `decimal` for floats, `datetime` for `Timestamp`). |
| `@PathParam` / `@QueryParam` / `@BodyParam` / `@FileParam` | Sets `FieldInfo.ParamType`. |

### Service Method Annotations

Service methods attached to either pointer (`*Svc`) or value (`Svc`) receivers are collected even if parsed before the `@Service` type declaration. Only methods with `@Http:` are emitted.

| Annotation | Format / Meaning |
| --- | --- |
| `@Http:` | `<VERB> <path>` (e.g., `GET /{id}` or `POST /search`). Defaults to `GET` if verb is omitted. |
| `@PathParam:` | `<name> \| <type> \| <description>` |
| `@QueryParam:` | `<name> \| <type> \| <description>` (prefix type with `[]` for arrays). |
| `@BodyParam:` | `<name> \| <type> \| <description>` (prefix type with `[]` for arrays). |
| `@FileParam:` | `<name> \| <type> \| <description>` |
| `@Return:` | Return type name; supports generics (e.g., `EntityResponse<User>`, `EntitiesResponse<User>`) and `StreamContent`. |
| `@Context:` | Download filename for `StreamContent` responses (defaults to `export`). |
| `@Upload:` | `<methodName>` marks the method as a file-upload URL helper (`IsFileUpload = true`). |
| `@Exclude` | Comment line ignored by the method parser. |

## Go-to-TypeScript Type Mapping

Defined in [model/ts_types.go](model/ts_types.go) and used by `processor.ResolveTsType`:

| Go / Annotation Type | TypeScript Type |
| --- | --- |
| `int`, `int8`, `int16`, `int32`, `int64`, `uint`, `uint8`, `uint16`, `uint32`, `uint64`, `byte`, `rune`, `float`, `float32`, `float64`, `double`, `sint*`, `fixed*`, `sfixed*`, `Timestamp` | `number` |
| `bool` | `boolean` |
| `string` | `string` |
| `bytes`, `StreamContent` | `File` |
| `any`, `interface{}` | `any` |
| `Json`, `map[K]V` (parser maps Go maps to `Json`) | `Record<string,any>` (or `Record<K,V>` in `model.GetTsType`) |
| `[]T` | `T[]` |
| `Outer[A, B]` / `Outer<A, B>` | `Outer<A, B>` (nested generics supported) |
| Flag enum (`EnumInfo.IsFlags == true`) | `number` in method parameter resolution |

## Guidelines & Invariants for Coding Agents

1. **Preserve exported APIs**: Do not break exported signatures across `generator`, `model`, `parser`, `processor`, `processor_ts`, `processor_ng`, `processor_html`, and `templates/docs` unless explicitly requested.
2. **Path-traversal safety**: Every annotation-derived output filename must go through `processor.SanitizeName` and `processor.ConfinedJoin` (or `BaseProcessor.WriteConfinedFile`).
3. **URL parameter encoding**: Keep query parameter values wrapped in `encodeURIComponent(String(...))`. Keep path parameters as raw `${param}` placeholders because fronting proxies can mishandle encoded `:`/`/` in ID-style segments (per commit `1202e91`).
4. **Determinism & concurrency**:
   - Sort map keys (folders, imports, exports) so generated output is deterministic across runs.
   - Guard shared singletons and registries with `sync.RWMutex`; do not mutate package-level type maps during generation.
   - Prefer shared helpers in `processor/ts_helpers.go` instead of duplicating logic between `processor_ts` and `processor_ng`.
5. **Error handling**: Never call `log.Fatal` or `panic` inside library packages; return errors wrapped with `%w`. Check file `Close()` errors when writing outputs.
6. **Deep clones**: Every `Clone()` method in `model` must allocate new slices/maps instead of appending onto the shallow-copied backing array.
7. **HTML template quirks**:
   - Write static CSS (`docs.STYLES_FULL_TMPL`, ~2.9 MB) directly via `os.WriteFile`; never pass it through `html/template`.
   - Keep `label[for=r-{{.TsName}}]` unquoted inside nested `{{range}}` `<style>` blocks in [templates/docs/types.go](templates/docs/types.go) to avoid Go `html/template`'s ambiguous URL context error on range re-entry.
8. **Testing**:
   - Keep new tests self-contained in `test/` using `t.TempDir()`.
   - Keep external-repo integration tests guarded with `skipCI(t)` and `skipIfUnavailable(t, ...)`.

## Verification Commands

```bash
go vet ./...
go test -race -v ./...
```
