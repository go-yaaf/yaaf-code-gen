package processor_ts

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
	tsProcessorMu   sync.RWMutex
	tsProcessorInst *TsProcessor
)

// TsProcessor - TS processor converts meta model to Axios TypeScript files
type TsProcessor struct {
	processor.BaseProcessor
}

// NewTsProcessor - Factory method
func NewTsProcessor(m *model.MetaModel, output string) processor.Processor {
	p := &TsProcessor{BaseProcessor: processor.BaseProcessor{
		Output: output,
		Model:  m,
	}}
	tsProcessorMu.Lock()
	tsProcessorInst = p
	tsProcessorMu.Unlock()
	return p
}

func GetTsProcessor() *TsProcessor {
	tsProcessorMu.RLock()
	defer tsProcessorMu.RUnlock()
	return tsProcessorInst
}

// Start the processor
func (p *TsProcessor) Start() error {
	flagEnums := processor.CollectFlagEnums(p.Model)

	if _, err := p.handleTsEnums(); err != nil {
		return err
	}

	if err := p.handleTsClasses(flagEnums); err != nil {
		return err
	}

	if err := p.handleTsServices(flagEnums); err != nil {
		return err
	}

	return p.generateClientEntryPoint()
}

// Generate TypeScript index
func (p *TsProcessor) generateIndexTs(data []string, folder string) error {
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
