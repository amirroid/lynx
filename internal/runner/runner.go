package runner

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"lynx/internal/analyzer/html"
	"lynx/internal/analyzer/refs"
	"lynx/internal/analyzer/velocity"
	"lynx/internal/config"
	"lynx/internal/reporter"
)

type TemplateSet struct {
	Module    string
	Dir       string
	Templates []string
}

type Runner struct {
	cfg *config.Config
	rpt *reporter.Reporter
}

func New(cfg *config.Config, rpt *reporter.Reporter) *Runner {
	return &Runner{cfg: cfg, rpt: rpt}
}

func (r *Runner) Run() error {
	r.rpt.PrintBanner()

	r.rpt.StartSuite("Template Discovery")
	start := time.Now()

	sets := r.discoverTemplates()
	if len(sets) == 0 {
		r.rpt.LogTest("Template Discovery", reporter.StatusFail, "No template files found in any configured directory", time.Since(start))
		return fmt.Errorf("no templates found")
	}

	totalTemplates := 0
	for _, set := range sets {
		totalTemplates += len(set.Templates)
	}
	r.rpt.LogTest("Template Discovery", reporter.StatusPass,
		fmt.Sprintf("Found %d template(s) across %d module(s): %s",
			totalTemplates, len(sets), r.moduleSummary(sets)),
		time.Since(start))

	// Run each module
	for _, set := range sets {
		r.rpt.PrintModuleHeader(set.Module, set.Dir)
		r.analyzeModule(set)
	}

	r.rpt.PrintSummary()
	return nil
}

func (r *Runner) moduleSummary(sets []TemplateSet) string {
	parts := []string{}
	for _, set := range sets {
		parts = append(parts, fmt.Sprintf("%s(%d)", set.Module, len(set.Templates)))
	}
	return strings.Join(parts, ", ")
}

func (r *Runner) discoverTemplates() []TemplateSet {
	seen := map[string]bool{}
	var sets []TemplateSet

	for _, mod := range r.cfg.AllModules() {
		dir := mod.Dir
		if seen[dir] {
			continue
		}
		seen[dir] = true

		module := mod.Name
		var templates []string

		filepath.Walk(dir, func(path string, info os.FileInfo, err error) error {
			if err != nil {
				return nil
			}
			if !info.IsDir() && strings.HasSuffix(path, ".vm") {
				templates = append(templates, path)
			}
			return nil
		})

		if len(templates) > 0 {
			sets = append(sets, TemplateSet{
				Module:    module,
				Dir:       dir,
				Templates: templates,
			})
		}
	}

	return sets
}

func (r *Runner) analyzeModule(set TemplateSet) {
	r.rpt.SetModule(set.Module)

	r.rpt.StartSuite("Velocity Template Syntax Analysis")
	r.analyzeVelocitySyntax(set)

	if r.cfg.Checks.ValidateHTML {
		r.rpt.StartSuite("HTML Structure Analysis")
		r.analyzeHTMLStructure(set)
	}

	if r.cfg.Checks.ValidateRefs {
		r.rpt.StartSuite("CSS/JS/Image Reference Validation")
		r.analyzeReferences(set)
	}

	if r.cfg.Checks.ValidateCSRF {
		r.rpt.StartSuite("CSRF Protection Validation")
		r.analyzeCSRFProtection(set)
	}

	if r.cfg.Checks.ValidateForms {
		r.rpt.StartSuite("Form Structure Validation")
		r.analyzeFormStructure(set)
	}

	if r.cfg.Checks.ValidateA11y {
		r.rpt.StartSuite("Accessibility Analysis")
		r.analyzeAccessibility(set)
	}

	r.rpt.StartSuite("Template Consistency Checks")
	r.analyzeConsistency(set)
}

func (r *Runner) analyzeVelocitySyntax(set TemplateSet) {
	for i, path := range set.Templates {
		r.rpt.LogProgress(i+1, len(set.Templates), filepath.Base(path))

		start := time.Now()
		result, err := velocity.AnalyzeFile(path)
		if err != nil {
			r.rpt.LogTest(
				fmt.Sprintf("Syntax: %s", filepath.Base(path)),
				reporter.StatusFail,
				fmt.Sprintf("Analysis failed: %v", err),
				time.Since(start),
			)
			continue
		}

		errCount := 0
		warnCount := 0
		var issues []reporter.IssueDetail
		for _, issue := range result.Issues {
			detail := reporter.IssueDetail{
				Line:     issue.Line,
				Column:   issue.Column,
				Message:  issue.Message,
				Context:  issue.Context,
				Severity: issue.Type,
				Suggest:  velocitySuggestion(issue),
			}
			issues = append(issues, detail)
			if issue.Type == "error" {
				errCount++
			} else if issue.Type == "warning" {
				warnCount++
			}
		}

		if errCount > 0 {
			msgs := []string{}
			for _, issue := range result.Issues {
				if issue.Type == "error" {
					msgs = append(msgs, fmt.Sprintf("L%d: %s", issue.Line, issue.Message))
				}
			}
			r.rpt.LogTestDetailed(
				fmt.Sprintf("Syntax: %s", filepath.Base(path)),
				reporter.StatusFail,
				fmt.Sprintf("%d errors, %d warnings. Score: %.0f%% | %s",
					errCount, warnCount, result.Score, strings.Join(msgs[:min(3, len(msgs))], "; ")),
				time.Since(start),
				issues,
			)
		} else if warnCount > 0 {
			r.rpt.LogTestDetailed(
				fmt.Sprintf("Syntax: %s", filepath.Base(path)),
				reporter.StatusWarn,
				fmt.Sprintf("%d warnings. Score: %.0f%%", warnCount, result.Score),
				time.Since(start),
				issues,
			)
		} else {
			r.rpt.LogTest(
				fmt.Sprintf("Syntax: %s", filepath.Base(path)),
				reporter.StatusPass,
				fmt.Sprintf("Score: %.0f%% | %d variables, %d macros",
					result.Score, len(result.Variables), len(result.Macros)),
				time.Since(start),
			)
		}
	}
}

func (r *Runner) analyzeHTMLStructure(set TemplateSet) {
	for i, path := range set.Templates {
		r.rpt.LogProgress(i+1, len(set.Templates), filepath.Base(path))

		start := time.Now()
		result, err := html.AnalyzeFile(path)
		if err != nil {
			r.rpt.LogTest(
				fmt.Sprintf("HTML: %s", filepath.Base(path)),
				reporter.StatusFail,
				fmt.Sprintf("Analysis failed: %v", err),
				time.Since(start),
			)
			continue
		}

		errCount := 0
		warnCount := 0
		var issues []reporter.IssueDetail
		for _, issue := range result.Issues {
			detail := reporter.IssueDetail{
				Line:     issue.Line,
				Message:  issue.Message,
				Context:  issue.Context,
				Severity: issue.Type,
				Suggest:  htmlSuggestion(issue),
			}
			issues = append(issues, detail)
			if issue.Type == "error" {
				errCount++
			} else if issue.Type == "warning" {
				warnCount++
			}
		}

		if errCount > 0 {
			msgs := []string{}
			for _, issue := range result.Issues {
				if issue.Type == "error" {
					msgs = append(msgs, fmt.Sprintf("L%d: %s", issue.Line, issue.Message))
				}
			}
			r.rpt.LogTestDetailed(
				fmt.Sprintf("HTML: %s", filepath.Base(path)),
				reporter.StatusFail,
				fmt.Sprintf("%d errors. Score: %.0f%% | %s",
					errCount, result.Score, strings.Join(msgs[:min(3, len(msgs))], "; ")),
				time.Since(start),
				issues,
			)
		} else if warnCount > 0 {
			r.rpt.LogTestDetailed(
				fmt.Sprintf("HTML: %s", filepath.Base(path)),
				reporter.StatusWarn,
				fmt.Sprintf("%d warnings. Score: %.0f%%", warnCount, result.Score),
				time.Since(start),
				issues,
			)
		} else {
			r.rpt.LogTest(
				fmt.Sprintf("HTML: %s", filepath.Base(path)),
				reporter.StatusPass,
				fmt.Sprintf("Score: %.0f%% | Forms: %d, Tables: %d, Inputs: %d",
					result.Score, result.Meta.HasForms, result.Meta.HasTables, result.Meta.HasInputs),
				time.Since(start),
			)
		}
	}
}

func (r *Runner) analyzeReferences(set TemplateSet) {
	staticDir := r.cfg.StaticDir
	if staticDir == "" {
		staticDir = filepath.Join(set.Dir, "..", "static")
	}

	for i, path := range set.Templates {
		r.rpt.LogProgress(i+1, len(set.Templates), filepath.Base(path))

		start := time.Now()
		result, err := refs.AnalyzeFile(path, staticDir)
		if err != nil {
			r.rpt.LogTest(
				fmt.Sprintf("Refs: %s", filepath.Base(path)),
				reporter.StatusFail,
				fmt.Sprintf("Analysis failed: %v", err),
				time.Since(start),
			)
			continue
		}

		errCount := 0
		warnCount := 0
		var issues []reporter.IssueDetail
		for _, issue := range result.Issues {
			detail := reporter.IssueDetail{
				Line:     issue.Line,
				Message:  issue.Message,
				Context:  issue.Context,
				Severity: issue.Type,
				Suggest:  refsSuggestion(issue),
			}
			issues = append(issues, detail)
			if issue.Type == "error" {
				errCount++
			} else if issue.Type == "warning" {
				warnCount++
			}
		}

		if errCount > 0 {
			msgs := []string{}
			for _, issue := range result.Issues {
				if issue.Type == "error" {
					msgs = append(msgs, issue.Message)
				}
			}
			r.rpt.LogTestDetailed(
				fmt.Sprintf("Refs: %s", filepath.Base(path)),
				reporter.StatusFail,
				fmt.Sprintf("%d broken refs. %s",
					errCount, strings.Join(msgs[:min(2, len(msgs))], "; ")),
				time.Since(start),
				issues,
			)
		} else if warnCount > 0 {
			r.rpt.LogTestDetailed(
				fmt.Sprintf("Refs: %s", filepath.Base(path)),
				reporter.StatusWarn,
				fmt.Sprintf("%d warnings, %d refs checked", warnCount, len(result.Refs)),
				time.Since(start),
				issues,
			)
		} else {
			r.rpt.LogTest(
				fmt.Sprintf("Refs: %s", filepath.Base(path)),
				reporter.StatusPass,
				fmt.Sprintf("%d refs validated, all exist", len(result.Refs)),
				time.Since(start),
			)
		}
	}
}

func (r *Runner) analyzeCSRFProtection(set TemplateSet) {
	for i, path := range set.Templates {
		r.rpt.LogProgress(i+1, len(set.Templates), filepath.Base(path))

		start := time.Now()
		data, err := os.ReadFile(path)
		if err != nil {
			r.rpt.LogTest(
				fmt.Sprintf("CSRF: %s", filepath.Base(path)),
				reporter.StatusFail,
				fmt.Sprintf("Read failed: %v", err),
				time.Since(start),
			)
			continue
		}

		content := string(data)
		lines := strings.Split(content, "\n")
		hasForm := strings.Contains(content, "<form")
		hasCSRF := strings.Contains(content, "_csrf") || strings.Contains(content, "csrfToken")

		var issues []reporter.IssueDetail

		if hasForm && !hasCSRF {
			// Find the form line
			formLine := 0
			for li, line := range lines {
				if strings.Contains(line, "<form") {
					formLine = li + 1
					break
				}
			}
			issues = append(issues, reporter.IssueDetail{
				Line:     formLine,
				Message:  "Form found but no CSRF token detected",
				Severity: "error",
				Context:  "Forms that modify state must include a CSRF token to prevent cross-site request forgery attacks",
				Suggest:  "Add <input type=\"hidden\" name=\"_csrf\" value=\"$csrfToken\" /> inside the <form> tag",
			})
			r.rpt.LogTestDetailed(
				fmt.Sprintf("CSRF: %s", filepath.Base(path)),
				reporter.StatusFail,
				"Form found but no CSRF token detected",
				time.Since(start),
				issues,
			)
		} else if hasForm && hasCSRF {
			r.rpt.LogTest(
				fmt.Sprintf("CSRF: %s", filepath.Base(path)),
				reporter.StatusPass,
				"CSRF token present in form",
				time.Since(start),
			)
		} else {
			r.rpt.LogTest(
				fmt.Sprintf("CSRF: %s", filepath.Base(path)),
				reporter.StatusPass,
				"No forms in template",
				time.Since(start),
			)
		}
	}
}

func (r *Runner) analyzeFormStructure(set TemplateSet) {
	for i, path := range set.Templates {
		r.rpt.LogProgress(i+1, len(set.Templates), filepath.Base(path))

		start := time.Now()
		data, err := os.ReadFile(path)
		if err != nil {
			r.rpt.LogTest(
				fmt.Sprintf("Forms: %s", filepath.Base(path)),
				reporter.StatusFail,
				fmt.Sprintf("Read failed: %v", err),
				time.Since(start),
			)
			continue
		}

		content := string(data)
		lines := strings.Split(content, "\n")
		var issues []reporter.IssueDetail

		if strings.Contains(content, "<form") {
			if strings.Contains(content, "enctype=\"multipart/form-data\"") &&
				!strings.Contains(content, "method=\"post\"") {
				formLine := 0
				for li, line := range lines {
					if strings.Contains(line, "<form") {
						formLine = li + 1
						break
					}
				}
				issues = append(issues, reporter.IssueDetail{
					Line:     formLine,
					Message:  "Multipart form without POST method",
					Severity: "error",
					Context:  "Multipart form data requires POST method; GET forms cannot send multipart data",
					Suggest:  "Add method=\"post\" to the <form> tag",
				})
			}

			if strings.Contains(content, "method=\"get\"") &&
				strings.Contains(content, "enctype=\"multipart/form-data\"") {
				formLine := 0
				for li, line := range lines {
					if strings.Contains(line, "<form") {
						formLine = li + 1
						break
					}
				}
				issues = append(issues, reporter.IssueDetail{
					Line:     formLine,
					Message:  "GET form with multipart encoding",
					Severity: "error",
					Context:  "GET forms cannot use multipart encoding; use POST instead",
					Suggest:  "Change method=\"get\" to method=\"post\" or remove enctype attribute",
				})
			}

			// Check for forms missing action attribute
			for li, line := range lines {
				if strings.Contains(line, "<form") && !strings.Contains(line, "action=") {
					issues = append(issues, reporter.IssueDetail{
						Line:     li + 1,
						Message:  "Form missing action attribute",
						Severity: "warning",
						Context:  strings.TrimSpace(line),
						Suggest:  "Add action=\"...\" to specify the form submission endpoint",
					})
				}
			}
		}

		if len(issues) > 0 {
			r.rpt.LogTestDetailed(
				fmt.Sprintf("Forms: %s", filepath.Base(path)),
				reporter.StatusFail,
				fmt.Sprintf("%d form issue(s) found", len(issues)),
				time.Since(start),
				issues,
			)
		} else {
			r.rpt.LogTest(
				fmt.Sprintf("Forms: %s", filepath.Base(path)),
				reporter.StatusPass,
				"Form structure valid",
				time.Since(start),
			)
		}
	}
}

func (r *Runner) analyzeAccessibility(set TemplateSet) {
	for i, path := range set.Templates {
		r.rpt.LogProgress(i+1, len(set.Templates), filepath.Base(path))

		start := time.Now()
		data, err := os.ReadFile(path)
		if err != nil {
			r.rpt.LogTest(
				fmt.Sprintf("A11y: %s", filepath.Base(path)),
				reporter.StatusFail,
				fmt.Sprintf("Read failed: %v", err),
				time.Since(start),
			)
			continue
		}

		content := string(data)
		lines := strings.Split(content, "\n")
		var issues []reporter.IssueDetail

		// Check images for alt attributes
		imgCount := 0
		missingAltCount := 0
		for li, line := range lines {
			if strings.Contains(line, "<img") {
				imgCount++
				if !strings.Contains(line, "alt=") {
					missingAltCount++
					issues = append(issues, reporter.IssueDetail{
						Line:     li + 1,
						Message:  "Image missing alt attribute",
						Severity: "warning",
						Context:  strings.TrimSpace(line),
						Suggest:  "Add alt=\"description\" for screen readers and SEO",
					})
				}
			}
		}

		// Check for lang attribute on html
		if strings.Contains(content, "<html") {
			htmlLine := 0
			for li, line := range lines {
				if strings.Contains(line, "<html") {
					htmlLine = li + 1
					if !strings.Contains(line, "lang=") {
						issues = append(issues, reporter.IssueDetail{
							Line:     li + 1,
							Message:  "Missing lang attribute on <html>",
							Severity: "warning",
							Context:  strings.TrimSpace(line),
							Suggest:  "Add lang=\"en\" (or appropriate language code) for accessibility",
						})
					}
					break
				}
			}
			_ = htmlLine
		}

		// Check for tabindex
		for li, line := range lines {
			if strings.Contains(line, "tabindex=") {
				issues = append(issues, reporter.IssueDetail{
					Line:     li + 1,
					Message:  "Non-standard tabindex usage detected",
					Severity: "warning",
					Context:  strings.TrimSpace(line),
					Suggest:  "Avoid tabindex > 0; use natural DOM order for keyboard navigation",
				})
			}
		}

		// Check for missing form labels
		for li, line := range lines {
			if strings.Contains(line, "<input") && !strings.Contains(line, "type=\"hidden\"") &&
				!strings.Contains(line, "id=") {
				issues = append(issues, reporter.IssueDetail{
					Line:     li + 1,
					Message:  "Input element missing id/label association",
					Severity: "warning",
					Context:  strings.TrimSpace(line),
					Suggest:  "Add id attribute and a corresponding <label for=\"...\"> element",
				})
			}
		}

		// Check for heading hierarchy
		lastHeadingLevel := 0
		for li, line := range lines {
			trimmed := strings.TrimSpace(line)
			if strings.HasPrefix(trimmed, "<h") && len(trimmed) > 2 {
				level := 0
				if trimmed[2] >= '1' && trimmed[2] <= '6' {
					level = int(trimmed[2] - '0')
				}
				if level > 0 {
					if lastHeadingLevel > 0 && level > lastHeadingLevel+1 {
						issues = append(issues, reporter.IssueDetail{
							Line:     li + 1,
							Message:  fmt.Sprintf("Heading level skip: h%d after h%d", level, lastHeadingLevel),
							Severity: "warning",
							Context:  trimmed,
							Suggest:  fmt.Sprintf("Use h%d instead for proper heading hierarchy", lastHeadingLevel+1),
						})
					}
					lastHeadingLevel = level
				}
			}
		}

		if len(issues) > 0 {
			r.rpt.LogTestDetailed(
				fmt.Sprintf("A11y: %s", filepath.Base(path)),
				reporter.StatusWarn,
				fmt.Sprintf("%d accessibility issue(s) found", len(issues)),
				time.Since(start),
				issues,
			)
		} else {
			r.rpt.LogTest(
				fmt.Sprintf("A11y: %s", filepath.Base(path)),
				reporter.StatusPass,
				"Basic accessibility checks passed",
				time.Since(start),
			)
		}
	}
}

func (r *Runner) analyzeConsistency(set TemplateSet) {
	start := time.Now()

	type templateInfo struct {
		path      string
		variables map[string]bool
		forms     int
		tables    int
		sidebar   bool
		header    bool
		csrfToken bool
	}

	infos := map[string]*templateInfo{}

	for _, path := range set.Templates {
		data, err := os.ReadFile(path)
		if err != nil {
			continue
		}

		content := string(data)
		name := filepath.Base(path)

		info := &templateInfo{
			path:      path,
			variables: map[string]bool{},
		}

		for _, v := range strings.Split(content, "\n") {
			v = strings.TrimSpace(v)
			if strings.Contains(v, "$") {
				for _, word := range strings.Fields(v) {
					if strings.HasPrefix(word, "$") {
						info.variables[word] = true
					}
				}
			}
		}

		info.forms = strings.Count(content, "<form")
		info.tables = strings.Count(content, "<table")
		info.sidebar = strings.Contains(content, "sidebar")
		info.header = strings.Contains(content, "header")
		info.csrfToken = strings.Contains(content, "_csrf") || strings.Contains(content, "csrfToken")

		infos[name] = info
	}

	var issues []reporter.IssueDetail

	for name, info := range infos {
		if info.forms > 0 && !info.csrfToken {
			issues = append(issues, reporter.IssueDetail{
				Message:  fmt.Sprintf("%s: Form without CSRF token", name),
				Severity: "warning",
				Context:  fmt.Sprintf("Template has %d form(s) but no CSRF token reference", info.forms),
				Suggest:  "Add _csrf or csrfToken variable to protect against CSRF attacks",
			})
		}

		if info.forms > 0 && !info.sidebar {
			issues = append(issues, reporter.IssueDetail{
				Message:  fmt.Sprintf("%s: Form page without sidebar", name),
				Severity: "info",
				Context:  "Form page doesn't reference a sidebar component",
				Suggest:  "Consider adding sidebar for consistent navigation across admin pages",
			})
		}

		if info.forms > 0 && !info.header {
			issues = append(issues, reporter.IssueDetail{
				Message:  fmt.Sprintf("%s: Form page without header", name),
				Severity: "info",
				Context:  "Form page doesn't reference a header component",
				Suggest:  "Consider adding header for consistent layout across admin pages",
			})
		}
	}

	if len(issues) > 0 {
		r.rpt.LogTestDetailed(
			"Cross-template Consistency",
			reporter.StatusWarn,
			fmt.Sprintf("%d consistency issue(s) found", len(issues)),
			time.Since(start),
			issues,
		)
	} else {
		r.rpt.LogTest(
			"Cross-template Consistency",
			reporter.StatusPass,
			fmt.Sprintf("All %d templates consistent", len(infos)),
			time.Since(start),
		)
	}
}

// velocitySuggestion generates a helpful suggestion for a velocity issue.
func velocitySuggestion(issue velocity.Issue) string {
	msg := strings.ToLower(issue.Message)
	switch {
	case strings.Contains(msg, "unclosed"):
		return "Ensure every #if/#foreach/#macro block is closed with a matching #end"
	case strings.Contains(msg, "orphaned #end"):
		return "Remove the extra #end or add the missing #if/#foreach/#macro block"
	case strings.Contains(msg, "inline event handler"):
		return "Use unobtrusive JavaScript: addEventListener() instead of onclick= attributes"
	case strings.Contains(msg, "unreachable"):
		return "Code after #return is never executed; remove or restructure the logic"
	case strings.Contains(msg, "deprecated"):
		return "Replace deprecated syntax with modern Velocity equivalents"
	case strings.Contains(msg, "empty block"):
		return "Add content or remove the empty directive"
	default:
		return ""
	}
}

// htmlSuggestion generates a helpful suggestion for an HTML issue.
func htmlSuggestion(issue html.Issue) string {
	msg := strings.ToLower(issue.Message)
	switch {
	case strings.Contains(msg, "missing doctype"):
		return "Add <!DOCTYPE html> as the first line for standards-compliant rendering"
	case strings.Contains(msg, "missing charset"):
		return "Add <meta charset=\"UTF-8\"> inside <head> for proper character encoding"
	case strings.Contains(msg, "missing viewport"):
		return "Add <meta name=\"viewport\" content=\"width=device-width, initial-scale=1\"> for responsive design"
	case strings.Contains(msg, "missing lang"):
		return "Add lang=\"en\" to <html> tag for screen reader compatibility"
	case strings.Contains(msg, "deprecated"):
		return "Remove deprecated HTML element; use modern CSS equivalents"
	case strings.Contains(msg, "inline style"):
		return "Move inline styles to a CSS class for better maintainability"
	case strings.Contains(msg, "inline event"):
		return "Use unobtrusive JavaScript instead of inline event handlers"
	case strings.Contains(msg, "missing alt"):
		return "Add alt attribute to image elements for accessibility"
	case strings.Contains(msg, "missing label"):
		return "Add <label> element associated with input via for/id attributes"
	case strings.Contains(msg, "form"):
		return "Ensure form has proper action, method, and CSRF protection"
	default:
		return ""
	}
}

// refsSuggestion generates a helpful suggestion for a reference issue.
func refsSuggestion(issue refs.Issue) string {
	msg := strings.ToLower(issue.Message)
	switch {
	case strings.Contains(msg, "file not found"):
		return "Verify the file path and ensure the referenced file exists in the static directory"
	case strings.Contains(msg, "relative path"):
		return "Check that relative paths are correct relative to the template location"
	case strings.Contains(msg, "css"):
		return "Ensure the CSS file is compiled and available in the static directory"
	case strings.Contains(msg, "javascript"):
		return "Ensure the JS file is compiled and available in the static directory"
	default:
		return ""
	}
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}
