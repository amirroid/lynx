package html

import (
	"fmt"
	"os"
	"regexp"
	"strings"
)

type Issue struct {
	Type    string
	Line    int
	Message string
	Context string
	Element string
}

type AnalysisResult struct {
	Path    string
	Issues  []Issue
	Score   float64
	Meta    MetaInfo
}

type MetaInfo struct {
	Title          string
	HasViewport    bool
	HasCharset     bool
	HasCSRFToken   bool
	HasForms       int
	HasTables      int
	HasInputs      int
	HasButtons     int
	HasLinks       int
	HasImages      int
	HasScripts     int
	HasStylesheets int
	HasLang        bool
	HasDoctype     bool
}

type Analyzer struct {
	content string
	lines   []string
	issues  []Issue
}

func AnalyzeFile(path string) (*AnalysisResult, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read file: %w", err)
	}
	return Analyze(string(data), path)
}

func Analyze(content, path string) (*AnalysisResult, error) {
	a := &Analyzer{
		content: content,
		lines:   strings.Split(content, "\n"),
	}

	result := &AnalysisResult{
		Path: path,
	}

	a.checkDoctype()
	a.checkCharset()
	a.checkViewport()
	a.checkLang()
	a.checkCSRFToken()
	a.checkMetaTags()
	a.checkFormStructure()
	a.checkTableStructure()
	a.checkInputElements()
	a.checkButtonElements()
	a.checkLinkElements()
	a.checkImageElements()
	a.checkScriptElements()
	a.checkStylesheetElements()
	a.checkNestedForms()
	a.checkDeprecatedElements()
	a.checkA11y()
	a.checkSecurityIssues()

	result.Issues = a.issues
	result.Meta = a.getMetaInfo()
	result.Score = a.calculateScore()

	return result, nil
}

var (
	formTag      = regexp.MustCompile(`<form\b`)
	tableTag     = regexp.MustCompile(`<table\b`)
	inputTag     = regexp.MustCompile(`<input\b`)
	buttonTag    = regexp.MustCompile(`<button\b`)
	linkTag      = regexp.MustCompile(`<a\b`)
	imageTag     = regexp.MustCompile(`<img\b`)
	scriptTag    = regexp.MustCompile(`<script\b`)
	styleTag     = regexp.MustCompile(`<link\b[^>]*rel\s*=\s*["']stylesheet["']`)
 csrfPattern  = regexp.MustCompile(`name\s*=\s*["']_csrf["']`)
 viewportPat  = regexp.MustCompile(`<meta\s+name\s*=\s*["']viewport["']`)
 charsetPat   = regexp.MustCompile(`<meta\s+charset\s*=`)
 titlePat     = regexp.MustCompile(`<title>([^<]*)</title>`)
 langPat      = regexp.MustCompile(`<html[^>]*\slang\s*=`)
 doctypePat   = regexp.MustCompile(`<!DOCTYPE\s+html>`)
 actionPat    = regexp.MustCompile(`action\s*=\s*["']([^"']*)["']`)
 srcPat       = regexp.MustCompile(`src\s*=\s*["']([^"']*)["']`)
 altPat       = regexp.MustCompile(`alt\s*=\s*["']([^"']*)["']`)
 hrefPat      = regexp.MustCompile(`href\s*=\s*["']([^"']*)["']`)
 typePat      = regexp.MustCompile(`type\s*=\s*["']([^"']*)["']`)
)

func (a *Analyzer) checkDoctype() {
	if !doctypePat.MatchString(a.content) {
		a.addIssue("warning", 1, "Missing DOCTYPE declaration")
	}
}

func (a *Analyzer) checkCharset() {
	if !charsetPat.MatchString(a.content) {
		a.addIssue("warning", 1, "Missing charset meta tag")
	}
}

func (a *Analyzer) checkViewport() {
	if !viewportPat.MatchString(a.content) {
		a.addIssue("warning", 1, "Missing viewport meta tag - mobile responsiveness may fail")
	}
}

func (a *Analyzer) checkLang() {
	if !langPat.MatchString(a.content) {
		a.addIssue("info", 1, "Missing lang attribute on <html> element")
	}
}

func (a *Analyzer) checkCSRFToken() {
	if formTag.MatchString(a.content) && !csrfPattern.MatchString(a.content) {
		a.addIssue("error", 1, "Form found but no CSRF token (_csrf) detected")
	}
}

func (a *Analyzer) checkMetaTags() {
	if !titlePat.MatchString(a.content) {
		a.addIssue("info", 1, "Missing <title> tag")
	}
}

func (a *Analyzer) checkFormStructure() {
	for i, line := range a.lines {
		if !formTag.MatchString(line) {
			continue
		}

		methodMatch := regexp.MustCompile(`method\s*=\s*["']([^"']*)["']`).FindStringSubmatch(line)
		if methodMatch == nil {
			a.addIssue("warning", i+1, "Form missing method attribute")
		}

		enctypeMatch := regexp.MustCompile(`enctype\s*=\s*["']([^"']*)["']`).FindStringSubmatch(line)
		if enctypeMatch != nil && enctypeMatch[1] == "multipart/form-data" {
			if !strings.Contains(line, "POST") && (methodMatch == nil || methodMatch[1] != "POST") {
				a.addIssue("warning", i+1, "Multipart form should use POST method")
			}
		}

		actionMatch := actionPat.FindStringSubmatch(line)
		if actionMatch != nil {
			action := actionMatch[1]
			if strings.Contains(action, "javascript:") {
				a.addIssue("error", i+1, "Form action uses javascript: scheme")
			}
		}
	}
}

func (a *Analyzer) checkTableStructure() {
	for i, line := range a.lines {
		if !tableTag.MatchString(line) {
			continue
		}

		hasThead := false
		hasTbody := false
		for j := i; j < len(a.lines) && j < i+100; j++ {
			if strings.Contains(a.lines[j], "<thead") {
				hasThead = true
			}
			if strings.Contains(a.lines[j], "<tbody") {
				hasTbody = true
			}
			if strings.Contains(a.lines[j], "</table") {
				break
			}
		}

		if !hasThead {
			a.addIssue("warning", i+1, "Table missing <thead> section")
		}
		if !hasTbody {
			a.addIssue("info", i+1, "Table missing <tbody> section")
		}
	}
}

func (a *Analyzer) checkInputElements() {
	for i, line := range a.lines {
		if !inputTag.MatchString(line) {
			continue
		}

		typeMatch := typePat.FindStringSubmatch(line)
		if typeMatch == nil {
			a.addIssue("info", i+1, "Input element missing type attribute")
		}

		nameMatch := regexp.MustCompile(`name\s*=\s*["']([^"']*)["']`).FindStringSubmatch(line)
		if nameMatch == nil {
			a.addIssue("warning", i+1, "Input element missing name attribute")
		}

		if typeMatch != nil && typeMatch[1] == "file" {
			acceptMatch := regexp.MustCompile(`accept\s*=\s*["']([^"']*)["']`).FindStringSubmatch(line)
			if acceptMatch == nil {
				a.addIssue("info", i+1, "File input missing accept attribute")
			}
		}

		if typeMatch != nil && typeMatch[1] == "email" {
			if !strings.Contains(line, "pattern") && !strings.Contains(line, "type=\"email\"") {
				a.addIssue("info", i+1, "Email input could benefit from pattern validation")
			}
		}
	}
}

func (a *Analyzer) checkButtonElements() {
	for i, line := range a.lines {
		if !buttonTag.MatchString(line) {
			continue
		}

		typeMatch := typePat.FindStringSubmatch(line)
		if typeMatch == nil {
			a.addIssue("info", i+1, "Button missing type attribute (defaults to submit)")
		}
	}
}

func (a *Analyzer) checkLinkElements() {
	for i, line := range a.lines {
		if !linkTag.MatchString(line) {
			continue
		}

		hrefMatch := hrefPat.FindStringSubmatch(line)
		if hrefMatch == nil {
			a.addIssue("info", i+1, "Link missing href attribute")
			continue
		}

		href := hrefMatch[1]
		if href == "#" {
			a.addIssue("info", i+1, "Link with href=\"#\" - consider using button or JavaScript")
		}
		if strings.HasPrefix(href, "javascript:") {
			a.addIssue("warning", i+1, "Link uses javascript: scheme")
		}
		if strings.Contains(href, "onclick") {
			a.addIssue("warning", i+1, "Link has inline onclick handler")
		}
	}
}

func (a *Analyzer) checkImageElements() {
	for i, line := range a.lines {
		if !imageTag.MatchString(line) {
			continue
		}

		altMatch := altPat.FindStringSubmatch(line)
		if altMatch == nil || altMatch[1] == "" {
			a.addIssue("warning", i+1, "Image missing alt attribute")
		}

		srcMatch := srcPat.FindStringSubmatch(line)
		if srcMatch != nil {
			if strings.Contains(srcMatch[1], " ") {
				a.addIssue("error", i+1, "Image src contains spaces")
			}
		}
	}
}

func (a *Analyzer) checkScriptElements() {
	for i, line := range a.lines {
		if !scriptTag.MatchString(line) {
			continue
		}

		if strings.Contains(line, "integrity=") {
			a.addIssue("info", i+1, "Script has SRI integrity attribute (good)")
		}
	}
}

func (a *Analyzer) checkStylesheetElements() {
	for i, line := range a.lines {
		if !styleTag.MatchString(line) {
			continue
		}

		if strings.Contains(line, "media=") {
			a.addIssue("info", i+1, "Stylesheet has media attribute")
		}
	}
}

func (a *Analyzer) checkNestedForms() {
	depth := 0
	for i, line := range a.lines {
		if formTag.MatchString(line) {
			depth++
			if depth > 1 {
				a.addIssue("error", i+1, "Nested form detected - this is invalid HTML")
			}
		}
		if strings.Contains(line, "</form") {
			depth--
		}
	}
}

func (a *Analyzer) checkDeprecatedElements() {
	deprecated := []string{"<center", "<font", "<marquee", "<blink", "<frame", "<frameset"}
	for i, line := range a.lines {
		for _, elem := range deprecated {
			if strings.Contains(strings.ToLower(line), elem) {
				a.addIssue("warning", i+1, fmt.Sprintf("Deprecated HTML element detected: %s", elem))
			}
		}
	}
}

func (a *Analyzer) checkA11y() {
	for i, line := range a.lines {
		if strings.Contains(line, "tabindex") {
			tabMatch := regexp.MustCompile(`tabindex\s*=\s*["'](-?\d+)["']`).FindStringSubmatch(line)
			if tabMatch != nil && tabMatch[1] != "0" && tabMatch[1] != "-1" {
				a.addIssue("info", i+1, fmt.Sprintf("Non-standard tabindex value: %s", tabMatch[1]))
			}
		}

		if strings.Contains(line, "role=") {
			a.addIssue("info", i+1, "ARIA role detected")
		}

		if strings.Contains(line, "aria-label") || strings.Contains(line, "aria-labelledby") {
			a.addIssue("info", i+1, "ARIA label detected")
		}
	}
}

func (a *Analyzer) checkSecurityIssues() {
	for i, line := range a.lines {
		if strings.Contains(line, "target=\"_blank\"") && !strings.Contains(line, "rel=\"noopener\"") && !strings.Contains(line, "rel='noopener'") {
			a.addIssue("warning", i+1, "Links with target=\"_blank\" should have rel=\"noopener\"")
		}

		if strings.Contains(line, "eval(") {
			a.addIssue("warning", i+1, "eval() detected in script - potential security risk")
		}

		if strings.Contains(line, "innerHTML") {
			a.addIssue("info", i+1, "innerHTML usage detected - ensure content is sanitized")
		}
	}
}

func (a *Analyzer) getMetaInfo() MetaInfo {
	meta := MetaInfo{
		HasViewport:  viewportPat.MatchString(a.content),
		HasCharset:   charsetPat.MatchString(a.content),
		HasCSRFToken: csrfPattern.MatchString(a.content),
		HasLang:      langPat.MatchString(a.content),
		HasDoctype:   doctypePat.MatchString(a.content),
	}

	titleMatch := titlePat.FindStringSubmatch(a.content)
	if titleMatch != nil {
		meta.Title = titleMatch[1]
	}

	meta.HasForms = len(formTag.FindAllStringIndex(a.content, -1))
	meta.HasTables = len(tableTag.FindAllStringIndex(a.content, -1))
	meta.HasInputs = len(inputTag.FindAllStringIndex(a.content, -1))
	meta.HasButtons = len(buttonTag.FindAllStringIndex(a.content, -1))
	meta.HasLinks = len(linkTag.FindAllStringIndex(a.content, -1))
	meta.HasImages = len(imageTag.FindAllStringIndex(a.content, -1))
	meta.HasScripts = len(scriptTag.FindAllStringIndex(a.content, -1))
	meta.HasStylesheets = len(styleTag.FindAllStringIndex(a.content, -1))

	return meta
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
			score -= 10
		case "warning":
			score -= 3
		case "info":
			score -= 0.5
		}
	}
	if score < 0 {
		score = 0
	}
	return score
}
