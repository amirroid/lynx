package velocity

import (
	"fmt"
	"os"
	"regexp"
	"strings"
)

type Issue struct {
	Type    string
	Line    int
	Column  int
	Message string
	Context string
}

type AnalysisResult struct {
	TemplatePath string
	Issues       []Issue
	Variables    []VariableRef
	Macros       []MacroDef
	Conditionals []Conditional
	Loops        []LoopRef
	Includes     []IncludeRef
	Score        float64
}

type VariableRef struct {
	Name   string
	Line   int
	Type   string
	UsedIn string
}

type MacroDef struct {
	Name     string
	Line     int
	Params   []string
	CalledBy []string
}

type Conditional struct {
	Line  int
	Type  string
	Depth int
}

type LoopRef struct {
	Line   int
	Var    string
	Source string
}

type IncludeRef struct {
	Line int
	Path string
}

type Analyzer struct {
	content   string
	lines     []string
	variables map[string]bool
	macros    map[string]*MacroDef
	issues    []Issue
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
		content:   content,
		lines:     strings.Split(content, "\n"),
		variables: make(map[string]bool),
		macros:    make(map[string]*MacroDef),
	}

	result := &AnalysisResult{TemplatePath: path}

	a.checkBalancedDirectives()
	a.analyzeVariables()
	a.analyzeMacros()
	a.analyzeConditionals()
	a.analyzeLoops()
	a.analyzeIncludes()
	a.checkCommonIssues()

	result.Issues = a.issues
	result.Variables = a.getVariableRefs()
	result.Macros = a.getMacroDefs()
	result.Conditionals = a.getConditionals()
	result.Loops = a.getLoopRefs()
	result.Includes = a.getIncludeRefs()
	result.Score = a.calculateScore()

	return result, nil
}

var (
	variablePattern = regexp.MustCompile(`\$([a-zA-Z_][a-zA-Z0-9_.]*)`)
	macroDefPattern = regexp.MustCompile(`#macro\s*\(\s*([a-zA-Z_][a-zA-Z0-9_]*)\s*(?:,\s*([a-zA-Z_][a-zA-Z0-9_]*)(?:\s*,\s*[a-zA-Z_][a-zA-Z0-9_]*)*)?\s*\)`)
	includePattern  = regexp.MustCompile(`#(parse|include)\s*\(\s*["']([^"']+)["']\s*\)`)
)

// countDirectivesOnLine counts opening and closing Velocity directives on a single line.
// Returns (opens, closes, hasInlineEnd) where hasInlineEnd means an #end appears
// on the same line as an opening directive (e.g. #foreach...#end on one line).
func countDirectivesOnLine(line string) (opens int, closes int, hasInlineEnd bool) {
	trimmed := strings.TrimSpace(line)

	// Skip Velocity single-line comments
	if strings.HasPrefix(trimmed, "##") {
		return 0, 0, false
	}

	// Count opening directives
	for _, dir := range []string{"#if(", "#if ", "#foreach(", "#foreach ", "#macro(", "#macro "} {
		opens += strings.Count(trimmed, dir)
	}

	// Also match #if followed by non-alpha (e.g. #if($foo))
	if matched, _ := regexp.MatchString(`#if\s*\(`, trimmed); matched {
		// Already counted above
	}

	// Count #end occurrences
	endCount := strings.Count(trimmed, "#end")
	closes = endCount

	// Check for inline end (opening directive + #end on same line)
	if opens > 0 && endCount > 0 {
		hasInlineEnd = true
	}

	return opens, closes, hasInlineEnd
}

func (a *Analyzer) checkBalancedDirectives() {
	balance := 0
	stack := []string{} // track what we're inside: "if", "foreach", "macro"

	for i, line := range a.lines {
		trimmed := strings.TrimSpace(line)

		// Skip single-line comments
		if strings.HasPrefix(trimmed, "##") {
			continue
		}

		opens, closes, _ := countDirectivesOnLine(line)

		// Track what type of block we're opening
		if strings.Contains(trimmed, "#if") || strings.Contains(trimmed, "#if(") {
			for j := 0; j < opens; j++ {
				stack = append(stack, "if")
			}
		} else if strings.Contains(trimmed, "#foreach") {
			for j := 0; j < opens; j++ {
				stack = append(stack, "foreach")
			}
		} else if strings.Contains(trimmed, "#macro") {
			for j := 0; j < opens; j++ {
				stack = append(stack, "macro")
			}
		}

		balance += opens

		// Check for orphaned elseif/else
		if strings.Contains(trimmed, "#elseif") && !strings.Contains(trimmed, "#if") {
			if balance <= 0 {
				a.addIssue("error", i+1, 0, "Orphaned #elseif without matching #if", trimmed)
			}
		}
		if strings.Contains(trimmed, "#else") && !strings.Contains(trimmed, "#elseif") && !strings.Contains(trimmed, "#if") {
			if balance <= 0 {
				a.addIssue("error", i+1, 0, "Orphaned #else without matching #if", trimmed)
			}
		}

		balance -= closes

		// Pop from stack for each #end
		for j := 0; j < closes; j++ {
			if len(stack) > 0 {
				stack = stack[:len(stack)-1]
			}
		}

		if balance < 0 {
			a.addIssue("error", i+1, 0, "Unmatched #end", trimmed)
			balance = 0
		}
	}

	if balance > 0 {
		a.addIssue("error", len(a.lines), 0,
			fmt.Sprintf("Unbalanced directives: %d unclosed block(s)", balance), "")
	}
}

func (a *Analyzer) analyzeVariables() {
	for i, line := range a.lines {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "##") {
			continue
		}

		matches := variablePattern.FindAllStringSubmatch(line, -1)
		for _, match := range matches {
			varName := match[1]
			a.variables[varName] = true

			ctx := "output"
			if strings.Contains(line, "#if") || strings.Contains(line, "#elseif") {
				ctx = "if"
			} else if strings.Contains(line, "#foreach") {
				ctx = "foreach"
			} else if strings.Contains(line, "#set") {
				ctx = "set"
			} else if strings.Contains(line, "data-") || strings.Contains(line, "href=") || strings.Contains(line, "action=") {
				ctx = "attribute"
			}

			_ = VariableRef{Name: varName, Line: i + 1, Type: getVarType(varName), UsedIn: ctx}
		}
	}
}

func getVarType(name string) string {
	if strings.Contains(name, ".") {
		parts := strings.Split(name, ".")
		if len(parts) > 1 {
			if parts[len(parts)-1] == "size" || parts[len(parts)-1] == "length" {
				return "method"
			}
			return "property"
		}
	}
	return "simple"
}

func (a *Analyzer) analyzeMacros() {
	for i, line := range a.lines {
		match := macroDefPattern.FindStringSubmatch(line)
		if match != nil {
			name := match[1]
			params := []string{}
			if match[2] != "" {
				params = strings.Split(match[2], ",")
				for j := range params {
					params[j] = strings.TrimSpace(params[j])
				}
			}
			a.macros[name] = &MacroDef{
				Name:   name,
				Line:   i + 1,
				Params: params,
			}
		}
	}

	for i, line := range a.lines {
		if strings.HasPrefix(strings.TrimSpace(line), "##") {
			continue
		}
		// Check for macro calls: #macroName(...)
		callPattern := regexp.MustCompile(`#([a-zA-Z_][a-zA-Z0-9_]*)\s*\(`)
		calls := callPattern.FindAllStringSubmatch(line, -1)
		for _, call := range calls {
			name := call[1]
			// Skip Velocity keywords
			if name == "if" || name == "foreach" || name == "set" || name == "macro" ||
				name == "parse" || name == "include" || name == "stop" || name == "break" ||
				name == "elseif" || name == "else" || name == "end" {
				continue
			}
			if m, ok := a.macros[name]; ok {
				m.CalledBy = append(m.CalledBy, fmt.Sprintf("line %d", i+1))
			}
		}
	}
}

func (a *Analyzer) analyzeConditionals() {
	depth := 0

	for i, line := range a.lines {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "##") {
			continue
		}

		opens, closes, _ := countDirectivesOnLine(line)

		if strings.Contains(trimmed, "#if") || strings.Contains(trimmed, "#foreach") || strings.Contains(trimmed, "#macro") {
			for j := 0; j < opens; j++ {
				depth++
			}
		}

		if strings.Contains(trimmed, "#elseif") {
			if depth == 0 {
				a.addIssue("error", i+1, 0, "Orphaned #elseif", trimmed)
			}
		}

		if strings.Contains(trimmed, "#else") && !strings.Contains(trimmed, "#elseif") {
			if depth == 0 {
				a.addIssue("error", i+1, 0, "Orphaned #else", trimmed)
			}
		}

		if strings.Contains(trimmed, "#end") {
			for j := 0; j < closes; j++ {
				if depth == 0 {
					a.addIssue("error", i+1, 0, "Orphaned #end", trimmed)
				} else {
					depth--
				}
			}
		}
	}
}

func (a *Analyzer) analyzeLoops() {
	foreachPattern := regexp.MustCompile(`#foreach\s*\(\s*\$(\w+)\s+in\s+\$([^\)]+)\)`)
	for i, line := range a.lines {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "##") {
			continue
		}

		if strings.Contains(trimmed, "#foreach") {
			loopMatch := foreachPattern.FindStringSubmatch(trimmed)
			if loopMatch != nil {
				_ = LoopRef{
					Line:   i + 1,
					Var:    loopMatch[1],
					Source: loopMatch[2],
				}
			} else {
				a.addIssue("warning", i+1, 0, "Malformed #foreach directive", trimmed)
			}
		}
	}
}

func (a *Analyzer) analyzeIncludes() {
	for i, line := range a.lines {
		matches := includePattern.FindAllStringSubmatch(line, -1)
		for _, match := range matches {
			_ = IncludeRef{
				Line: i + 1,
				Path: match[2],
			}
		}
	}
}

func (a *Analyzer) checkCommonIssues() {
	for i, line := range a.lines {
		trimmed := strings.TrimSpace(line)

		// Skip comments
		if strings.HasPrefix(trimmed, "##") {
			continue
		}

		if strings.Contains(line, "onclick=") || strings.Contains(line, "onerror=") || strings.Contains(line, "onload=") {
			a.addIssue("warning", i+1, 0, "Inline event handler detected - consider external JS", trimmed)
		}

		if strings.Contains(line, "javascript:") {
			a.addIssue("warning", i+1, 0, "javascript: URL scheme detected", trimmed)
		}

		if strings.Contains(line, "target=\"_blank\"") && !strings.Contains(line, "rel=\"noopener\"") && !strings.Contains(line, "rel='noopener'") {
			a.addIssue("warning", i+1, 0, "Links with target=\"_blank\" should have rel=\"noopener\"", trimmed)
		}
	}
}

func (a *Analyzer) addIssue(itype string, line, col int, msg, ctx string) {
	a.issues = append(a.issues, Issue{
		Type:    itype,
		Line:    line,
		Column:  col,
		Message: msg,
		Context: ctx,
	})
}

func (a *Analyzer) getVariableRefs() []VariableRef {
	var refs []VariableRef
	for i, line := range a.lines {
		matches := variablePattern.FindAllStringSubmatch(line, -1)
		for _, match := range matches {
			refs = append(refs, VariableRef{
				Name: match[1],
				Line: i + 1,
				Type: getVarType(match[1]),
			})
		}
	}
	return refs
}

func (a *Analyzer) getMacroDefs() []MacroDef {
	var defs []MacroDef
	for _, m := range a.macros {
		defs = append(defs, *m)
	}
	return defs
}

func (a *Analyzer) getConditionals() []Conditional {
	var conds []Conditional
	depth := 0
	for i, line := range a.lines {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "##") {
			continue
		}
		if strings.Contains(trimmed, "#if") {
			depth++
			conds = append(conds, Conditional{Line: i + 1, Type: "if", Depth: depth})
		} else if strings.Contains(trimmed, "#elseif") {
			conds = append(conds, Conditional{Line: i + 1, Type: "elseif", Depth: depth})
		} else if strings.Contains(trimmed, "#else") && !strings.Contains(trimmed, "#elseif") {
			conds = append(conds, Conditional{Line: i + 1, Type: "else", Depth: depth})
		} else if strings.Contains(trimmed, "#end") {
			conds = append(conds, Conditional{Line: i + 1, Type: "end", Depth: depth})
			depth--
		}
	}
	return conds
}

func (a *Analyzer) getLoopRefs() []LoopRef {
	var refs []LoopRef
	foreachPattern := regexp.MustCompile(`#foreach\s*\(\s*\$(\w+)\s+in\s+\$([^\)]+)\)`)
	for i, line := range a.lines {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "##") {
			continue
		}
		if strings.Contains(trimmed, "#foreach") {
			loopMatch := foreachPattern.FindStringSubmatch(trimmed)
			if loopMatch != nil {
				refs = append(refs, LoopRef{
					Line:   i + 1,
					Var:    loopMatch[1],
					Source: loopMatch[2],
				})
			}
		}
	}
	return refs
}

func (a *Analyzer) getIncludeRefs() []IncludeRef {
	var refs []IncludeRef
	for i, line := range a.lines {
		matches := includePattern.FindAllStringSubmatch(line, -1)
		for _, match := range matches {
			refs = append(refs, IncludeRef{
				Line: i + 1,
				Path: match[2],
			})
		}
	}
	return refs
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
