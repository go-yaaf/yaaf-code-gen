package generator

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/go-yaaf/yaaf-code-gen/model"
	"github.com/go-yaaf/yaaf-code-gen/parser"
)

// parseFolders walks sourceFolders in deterministic sorted order and parses
// matching .go files into m.
func parseFolders(m *model.MetaModel, sourceFolders map[string]string, pathFilters []string) error {
	folders := make([]string, 0, len(sourceFolders))
	for folder := range sourceFolders {
		folders = append(folders, folder)
	}
	sort.Strings(folders)

	fileParser := parser.NewFileParser(m, pathFilters)
	for _, folder := range folders {
		if err := filepath.Walk(folder, func(filePath string, info os.FileInfo, err error) error {
			if err != nil {
				return err
			}
			if info.IsDir() || filepath.Ext(filePath) != ".go" {
				return nil
			}
			if !matchesPathFilter(filePath, pathFilters) {
				return nil
			}
			if parseErr := fileParser.ParseFile(filePath); parseErr != nil {
				return fmt.Errorf("parsing %s: %w", filePath, parseErr)
			}
			return nil
		}); err != nil {
			return err
		}
	}
	return nil
}

// matchesPathFilter reports whether filePath passes pathFilters (or belongs to yaaf-common).
func matchesPathFilter(filePath string, pathFilters []string) bool {
	if len(pathFilters) == 0 {
		return true
	}

	normalized := filepath.ToSlash(filePath)
	for _, filter := range pathFilters {
		if strings.Contains(normalized, filter) {
			return true
		}
	}

	return strings.Contains(normalized, "/yaaf-common/")
}
