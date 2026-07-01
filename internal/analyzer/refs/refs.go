package refs

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

type Issue struct {
	Type    string
	Line    int
	Message string
	Context string
	Path    string
}

type AnalysisResult struct {
	Path   string
	Issues []Issue
	Refs   []Reference
	Score  float64
}

type Reference struct {
	Line    int
	Type    string
	Path    string
	Exists  bool
	IsLocal bool
}

type Analyzer struct {
	content   string
	lines     []string
	staticDir string
	issues    []Issue
	refs      []Reference
}

func AnalyzeFile(path, staticDir string) (*AnalysisResult, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read file: %w", err)
	}
	return Analyze(string(data), path, staticDir)
}

func Analyze(content, path, staticDir string) (*AnalysisResult, error) {
	a := &Analyzer{
		content:   content,
		lines:     strings.Split(content, "\n"),
		staticDir: staticDir,
	}

	a.checkCSSReferences()
	a.checkJSReferences()
	a.checkImageReferences()
	a.checkLocalLinks()
	a.checkFormActions()

	return &AnalysisResult{
		Path:   path,
		Issues: a.issues,
		Refs:   a.refs,
		Score:  a.calculateScore(),
	}, nil
}

var (
	cssPattern    = regexp.MustCompile(`(?:href|src)\s*=\s*["']([^"']*\.(?:css))["']`)
	jsPattern     = regexp.MustCompile(`src\s*=\s*["']([^"']*\.(?:js))["']`)
	imgPattern    = regexp.MustCompile(`(?:src|href)\s*=\s*["']([^"']*\.(?:png|jpg|jpeg|gif|svg|webp|ico))["']`)
	linkPattern   = regexp.MustCompile(`href\s*=\s*["'](/[^"']*)["']`)
	actionPattern = regexp.MustCompile(`action\s*=\s*["'](/[^"']*)["']`)
)

func (a *Analyzer) checkCSSReferences() {
	for i, line := range a.lines {
		matches := cssPattern.FindAllStringSubmatch(line, -1)
		for _, match := range matches {
			ref := Reference{Line: i + 1, Type: "css", Path: match[1]}
			if !strings.HasPrefix(match[1], "http") {
				ref.IsLocal = true
				ref.Exists = a.checkFileExists(match[1])
				if !ref.Exists {
					a.addIssue("error", i+1, fmt.Sprintf("CSS file not found: %s", match[1]))
				}
			}
			a.refs = append(a.refs, ref)
		}
	}
}

func (a *Analyzer) checkJSReferences() {
	for i, line := range a.lines {
		matches := jsPattern.FindAllStringSubmatch(line, -1)
		for _, match := range matches {
			ref := Reference{Line: i + 1, Type: "js", Path: match[1]}
			if !strings.HasPrefix(match[1], "http") {
				ref.IsLocal = true
				ref.Exists = a.checkFileExists(match[1])
				if !ref.Exists {
					a.addIssue("error", i+1, fmt.Sprintf("JS file not found: %s", match[1]))
				}
			}
			a.refs = append(a.refs, ref)
		}
	}
}

func (a *Analyzer) checkImageReferences() {
	for i, line := range a.lines {
		matches := imgPattern.FindAllStringSubmatch(line, -1)
		for _, match := range matches {
			ref := Reference{Line: i + 1, Type: "image", Path: match[1]}
			if !strings.HasPrefix(match[1], "http") && !strings.HasPrefix(match[1], "data:") {
				ref.IsLocal = true
				ref.Exists = a.checkFileExists(match[1])
				if !ref.Exists {
					a.addIssue("warning", i+1, fmt.Sprintf("Image not found: %s", match[1]))
				}
			}
			a.refs = append(a.refs, ref)
		}
	}
}

func (a *Analyzer) checkLocalLinks() {
	for i, line := range a.lines {
		matches := linkPattern.FindAllStringSubmatch(line, -1)
		for _, match := range matches {
			a.refs = append(a.refs, Reference{
				Line:    i + 1,
				Type:    "link",
				Path:    match[1],
				IsLocal: true,
				Exists:  true,
			})
		}
	}
}

func (a *Analyzer) checkFormActions() {
	for i, line := range a.lines {
		matches := actionPattern.FindAllStringSubmatch(line, -1)
		for _, match := range matches {
			a.refs = append(a.refs, Reference{
				Line:    i + 1,
				Type:    "form_action",
				Path:    match[1],
				IsLocal: true,
				Exists:  true,
			})
		}
	}
}

func (a *Analyzer) checkFileExists(refPath string) bool {
	if a.staticDir == "" {
		return true
	}

	cleanPath := strings.TrimPrefix(refPath, "/static/")
	fullPath := filepath.Join(a.staticDir, cleanPath)
	_, err := os.Stat(fullPath)
	return err == nil
}

func (a *Analyzer) addIssue(itype string, line int, msg string) {
	ctx := ""
	if line > 0 && line <= len(a.lines) {
		ctx = strings.TrimSpace(a.lines[line-1])
	}
	a.issues = append(a.issues, Issue{
		Type:    itype,
		Line:    line,
		Message: msg,
		Context: ctx,
	})
}

func (a *Analyzer) calculateScore() float64 {
	score := 100.0
	for _, issue := range a.issues {
		switch issue.Type {
		case "error":
			score -= 15
		case "warning":
			score -= 5
		case "info":
			score -= 1
		}
	}
	if score < 0 {
		score = 0
	}
	return score
}
