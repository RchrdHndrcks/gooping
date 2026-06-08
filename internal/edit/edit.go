package edit

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/RchrdHndrcks/falopa/gooping/internal/spec"
)

type Parser struct{}

func NewParser() *Parser {
	return &Parser{}
}

func (p *Parser) Parse(text string) ([]spec.EditOperation, error) {
	var edits []spec.EditOperation
	remaining := text

	for {
		startIdx := strings.Index(remaining, "<gooping:edit")
		if startIdx == -1 {
			break
		}

		block := remaining[startIdx:]

		closeStart := strings.Index(block, ">")
		if closeStart == -1 {
			return nil, fmt.Errorf("unclosed gooping:edit tag")
		}

		tagContent := block[len("<gooping:edit"):closeStart]
		path := parseAttr(tagContent, "path")
		mode := parseAttr(tagContent, "mode")

		if path == "" {
			return nil, fmt.Errorf("missing path attribute in gooping:edit")
		}

		endTag := "</gooping:edit>"
		endIdx := strings.Index(block, endTag)
		if endIdx == -1 {
			return nil, fmt.Errorf("unclosed gooping:edit for path %s", path)
		}

		content := block[closeStart+1 : endIdx]

		search, replace := splitSearchReplace(content)
		edits = append(edits, spec.EditOperation{
			Path:    path,
			Search:  search,
			Replace: replace,
			Mode:    mode,
		})

		remaining = block[endIdx+len(endTag):]
	}

	return edits, nil
}

func parseAttr(tagContent, name string) string {
	marker := name + "=\""
	idx := strings.Index(tagContent, marker)
	if idx == -1 {
		return ""
	}
	start := idx + len(marker)
	end := strings.Index(tagContent[start:], "\"")
	if end == -1 {
		return ""
	}
	return tagContent[start : start+end]
}

func splitSearchReplace(content string) (string, string) {
	marker := "---SEARCH---"
	searchIdx := strings.Index(content, marker)
	if searchIdx == -1 {
		return "", content
	}

	afterSearch := content[searchIdx+len(marker):]

	replaceMarker := "---REPLACE---"
	replaceIdx := strings.Index(afterSearch, replaceMarker)
	if replaceIdx == -1 {
		return strings.TrimSpace(afterSearch), ""
	}

	search := strings.TrimSpace(afterSearch[:replaceIdx])
	replace := strings.TrimSpace(afterSearch[replaceIdx+len(replaceMarker):])

	return search, replace
}

type Applier struct {
	WorkDir string
}

func NewApplier(workDir string) *Applier {
	return &Applier{WorkDir: workDir}
}

func (a *Applier) Apply(edits []spec.EditOperation) error {
	for _, edit := range edits {
		if err := a.applyOne(edit); err != nil {
			return fmt.Errorf("apply %s: %w", edit.Path, err)
		}
	}
	return nil
}

func (a *Applier) applyOne(edit spec.EditOperation) error {
	fullPath := filepath.Join(a.WorkDir, edit.Path)

	if edit.Mode == "create" || (edit.Search == "" && edit.Replace != "") {
		dir := filepath.Dir(fullPath)
		if err := os.MkdirAll(dir, 0755); err != nil {
			return fmt.Errorf("create dir: %w", err)
		}
		return os.WriteFile(fullPath, []byte(edit.Replace), 0644)
	}

	if edit.Mode == "delete" {
		return os.Remove(fullPath)
	}

	data, err := os.ReadFile(fullPath)
	if err != nil {
		return fmt.Errorf("read file: %w", err)
	}

	content := string(data)
	if edit.Search != "" {
		if !strings.Contains(content, edit.Search) {
			return fmt.Errorf("search string not found in %s", edit.Path)
		}
		content = strings.Replace(content, edit.Search, edit.Replace, 1)
	} else {
		content = edit.Replace
	}

	if err := os.WriteFile(fullPath, []byte(content), 0644); err != nil {
		return fmt.Errorf("write file: %w", err)
	}

	return nil
}

type Safety struct {
	ProtectedPaths []string
	SuspiciousPatterns []string
}

func NewSafety(protectedPaths []string) *Safety {
	return &Safety{
		ProtectedPaths: protectedPaths,
		SuspiciousPatterns: []string{
			"os\\.RemoveAll",
			"exec\\.Command",
			"ioutil\\.WriteFile",
			"syscall\\.",
			"unsafe\\.",
		},
	}
}

func (s *Safety) Check(edits []spec.EditOperation) error {
	for _, edit := range edits {
		if isProtected(edit.Path, s.ProtectedPaths) {
			return &Violation{
				File:   edit.Path,
				Detail: "protected file",
			}
		}
		if matchesSuspicious(edit.Search+"\n"+edit.Replace, s.SuspiciousPatterns) {
			return &Violation{
				File:   edit.Path,
				Detail: "suspicious pattern",
			}
		}
	}
	return nil
}

type Violation struct {
	File   string
	Detail string
}

func (v *Violation) Error() string {
	return fmt.Sprintf("safety violation: %s (file: %s)", v.Detail, v.File)
}

func isProtected(path string, protectedPaths []string) bool {
	for _, p := range protectedPaths {
		if matched, _ := filepath.Match(p, path); matched {
			return true
		}
		if strings.Contains(path, p) {
			return true
		}
	}
	return false
}

func matchesSuspicious(content string, patterns []string) bool {
	for _, pattern := range patterns {
		if strings.Contains(content, pattern) {
			return true
		}
	}
	return false
}

func ValidateEdit(edit spec.EditOperation) error {
	if edit.Path == "" {
		return fmt.Errorf("edit path is required")
	}
	if edit.Mode == "" && edit.Search == "" && edit.Replace == "" {
		return fmt.Errorf("edit must have search+replace, replace, or mode")
	}
	return nil
}
