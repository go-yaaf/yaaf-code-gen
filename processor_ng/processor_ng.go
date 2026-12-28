package processor_ng

import (
	"bytes"
	"fmt"
	"sort"
	"sync"
	"text/template"

	"github.com/go-yaaf/yaaf-code-gen/model"
	"github.com/go-yaaf/yaaf-code-gen/processor"
)

var (
	ngProcessorMu   sync.RWMutex
	ngProcessorInst *NgProcessor
)

// NgProcessor - Angular processor converts meta model to Angular TypeScript files
type NgProcessor struct {
	processor.BaseProcessor
}

// NewTsProcessor - Factory method
func NewTsProcessor(m *model.MetaModel, output string) processor.Processor {
	p := &NgProcessor{BaseProcessor: processor.BaseProcessor{
		Output: output,
		Model:  m,
	}}
	ngProcessorMu.Lock()
	ngProcessorInst = p
	ngProcessorMu.Unlock()
	return p
}

func GetTsProcessor() *NgProcessor {
	ngProcessorMu.RLock()
	defer ngProcessorMu.RUnlock()
	return ngProcessorInst
}

// Start the processor
func (p *NgProcessor) Start() error {
	flagEnums := processor.CollectFlagEnums(p.Model)

	if _, err := p.handleTsEnums(); err != nil {
		return err
	}

	if err := p.handleTsClasses(flagEnums); err != nil {
		return err
	}

	return p.handleTsServices(flagEnums)
}

// Generate TypeScript index
func (p *NgProcessor) generateIndexTs(data []string, folder string) error {
	sorted := make([]string, len(data))
	copy(sorted, data)
	sort.Strings(sorted)

	tmpl, err := template.New("index.ts.tpl").Parse(indexTsTemplate)
	if err != nil {
		return fmt.Errorf("parsing index.ts template: %w", err)
	}
	var content bytes.Buffer
	if err := tmpl.Execute(&content, sorted); err != nil {
		return fmt.Errorf("executing index.ts template: %w", err)
	}

	fileName, err := processor.ConfinedJoin(folder, "index.ts")
	if err != nil {
		return err
	}
	return p.WriteFileChecked(fileName, content.String())
}
