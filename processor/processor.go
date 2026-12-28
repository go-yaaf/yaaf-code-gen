package processor

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/go-yaaf/yaaf-code-gen/model"
)

// SanitizeName reduces an arbitrary (possibly annotation-derived) identifier to
// a single, path-safe file-name component. Model names such as service TsName,
// @Context and @Path values originate from free-text source comments; using them
// verbatim in an output path would allow path traversal (e.g. "../../../etc/x").
// This strips null bytes, keeps only the final path component, and removes
// separators / parent refs.
func SanitizeName(name string) string {
	cleaned := strings.ReplaceAll(strings.TrimSpace(name), "\x00", "")
	// Normalize Windows-style separators so traversal is collapsed regardless of
	// the host OS, then keep only the final path component.
	normalized := strings.ReplaceAll(cleaned, "\\", "/")
	base := filepath.Base(filepath.Clean(normalized))
	base = strings.ReplaceAll(base, "/", "")
	base = strings.ReplaceAll(base, "\\", "")
	if base == "." || base == ".." {
		return ""
	}
	return base
}

// ConfinedJoin joins base with the given (already file-name-shaped) segment and
// verifies the result stays strictly within base. It is a defense-in-depth check
// on top of SanitizeName: it returns an error if segment is empty, resolves to
// base itself, or would escape base.
func ConfinedJoin(base, segment string) (string, error) {
	if segment == "" {
		return "", fmt.Errorf("refusing to write empty segment under %q", base)
	}
	joined := filepath.Join(base, segment)
	absBase, err := filepath.Abs(base)
	if err != nil {
		return "", err
	}
	absJoined, err := filepath.Abs(joined)
	if err != nil {
		return "", err
	}
	rel, err := filepath.Rel(absBase, absJoined)
	if err != nil || rel == "." || rel == ".." || strings.HasPrefix(rel, ".."+string(os.PathSeparator)) {
		return "", fmt.Errorf("refusing to write outside target folder: %q", joined)
	}
	return joined, nil
}

// Processor interface
type Processor interface {
	Start() error
}

// BaseProcessor holds shared processor state and file helpers.
type BaseProcessor struct {
	Output     string
	Model      *model.MetaModel
	ApiName    string // API Documentation name
	ApiVersion string // API version
}

// EnsureDir creates dir and any missing parent directories with restricted permissions.
func (p *BaseProcessor) EnsureDir(dir string) error {
	if err := os.MkdirAll(dir, 0o750); err != nil {
		return fmt.Errorf("creating directory %q: %w", dir, err)
	}
	return nil
}

// WriteFileChecked writes content to filePath and checks both write and close errors.
func (p *BaseProcessor) WriteFileChecked(filePath, content string) (err error) {
	f, err := os.Create(filePath)
	if err != nil {
		return fmt.Errorf("creating file %q: %w", filePath, err)
	}
	defer func() {
		if cerr := f.Close(); cerr != nil && err == nil {
			err = fmt.Errorf("closing file %q: %w", filePath, cerr)
		}
	}()
	if _, err = f.WriteString(content); err != nil {
		return fmt.Errorf("writing file %q: %w", filePath, err)
	}
	return nil
}

// WriteConfinedFile sanitizes rawName, confines the target path to folder, and writes content.
// It returns the sanitized base name used (without ext) when written.
func (p *BaseProcessor) WriteConfinedFile(folder, rawName, ext, content string) (string, error) {
	safeName := SanitizeName(rawName)
	if safeName == "" {
		return "", fmt.Errorf("unsafe name %q", rawName)
	}
	fileName, err := ConfinedJoin(folder, safeName+ext)
	if err != nil {
		return "", err
	}
	if err := p.WriteFileChecked(fileName, content); err != nil {
		return "", err
	}
	return safeName, nil
}

// FileCopy copies a single file from src to dst
func (p *BaseProcessor) FileCopy(src, dst string) (err error) {
	srcFd, err := os.Open(src)
	if err != nil {
		return err
	}
	defer func() {
		_ = srcFd.Close()
	}()

	srcInfo, err := srcFd.Stat()
	if err != nil {
		return err
	}

	dstFd, err := os.Create(dst)
	if err != nil {
		return err
	}
	defer func() {
		if cerr := dstFd.Close(); cerr != nil && err == nil {
			err = cerr
		}
	}()

	if _, err = io.Copy(dstFd, srcFd); err != nil {
		return err
	}
	return os.Chmod(dst, srcInfo.Mode())
}

// DirCopy copies a whole directory recursively
func (p *BaseProcessor) DirCopy(src string, dst string) error {
	fileInfo, err := os.Stat(src)
	if err != nil {
		return err
	}

	if err = os.MkdirAll(dst, fileInfo.Mode()); err != nil {
		return err
	}

	fds, err := os.ReadDir(src)
	if err != nil {
		return err
	}
	for _, fd := range fds {
		srcPath := filepath.Join(src, fd.Name())
		dstPath := filepath.Join(dst, fd.Name())

		if fd.IsDir() {
			if err = p.DirCopy(srcPath, dstPath); err != nil {
				return err
			}
		} else {
			if err = p.FileCopy(srcPath, dstPath); err != nil {
				return err
			}
		}
	}
	return nil
}

// TrimNewLines collapses any run of 3 or more consecutive newlines into two newlines.
func (p *BaseProcessor) TrimNewLines(source string) string {
	var b strings.Builder
	b.Grow(len(source))
	newlines := 0
	for i := 0; i < len(source); i++ {
		ch := source[i]
		if ch == '\n' {
			newlines++
			if newlines <= 2 {
				b.WriteByte(ch)
			}
		} else {
			newlines = 0
			b.WriteByte(ch)
		}
	}
	return b.String()
}
