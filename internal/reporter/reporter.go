package reporter

import (
	"fmt"
	"strings"
	"time"
)

const (
	bold      = "\033[1m"
	dim       = "\033[2m"
	italic    = "\033[3m"
	underline = "\033[4m"
	reset     = "\033[0m"

	red    = "\033[31m"
	green  = "\033[32m"
	yellow = "\033[33m"
	blue   = "\033[34m"
	cyan   = "\033[36m"
	white  = "\033[37m"

	brightRed     = "\033[91m"
	brightGreen   = "\033[92m"
	brightYellow  = "\033[93m"
	brightBlue    = "\033[94m"
	brightMagenta = "\033[95m"
	brightCyan    = "\033[96m"
	brightWhite   = "\033[97m"
)

type Status int

const (
	StatusPass Status = iota
	StatusFail
	StatusWarn
	StatusInfo
)

type IssueDetail struct {
	Line     int
	Column   int
	Message  string
	Context  string // e.g. the line content
	Suggest  string // suggested fix
	Severity string // "error", "warning", "info"
}

type TestResult struct {
	Name     string
	Status   Status
	Message  string
	Duration time.Duration
	Issues   []IssueDetail
}

type SuiteResult struct {
	Name      string
	Module    string // module name (e.g. "ktor_admin", "fluent_admin")
	Results   []TestResult
	StartTime time.Time
	EndTime   time.Time
}

type Reporter struct {
	suites       []SuiteResult
	current      *SuiteResult
	totalPass    int
	totalFail    int
	totalWarn    int
	width        int
	currentModule string
}

func NewReporter() *Reporter {
	return &Reporter{width: 60}
}

func (r *Reporter) SetModule(name string) {
	r.currentModule = name
}

func (r *Reporter) PrintBanner() {
	fmt.Println()
	fmt.Printf("  %s%s ╭──────────────────────────────────────────────────────────╮ %s\n", cyan, bold, reset)
	fmt.Printf("  %s%s │                                                          │ %s\n", cyan, bold, reset)
	fmt.Printf("  %s%s │   ▀▛▘▞▌▌▌▌▌▌▌▌▌▌▌▌▌▌▌▌▌▌▌▌▌▌▌▌▌▌▌▌▌▌▌▌▌▌▌▌▌▌▌▌▌▌▌   │ %s\n", cyan, bold, reset)
	fmt.Printf("  %s%s │   %sLynx%s  %sdetects template issues before they          %s  │ %s\n", cyan, bold, reset, brightWhite, bold, dim, reset)
	fmt.Printf("  %s%s │   %s      %sreach production.                            %s  │ %s\n", cyan, bold, reset, brightWhite, dim, reset)
	fmt.Printf("  %s%s │                                                          │ %s\n", cyan, bold, reset)
	fmt.Printf("  %s%s │   %sVelocity %s· %sHTML %s· %sRefs %s· %sCSRF %s· %sA11y %s· %sForms      %s  │ %s\n", cyan, bold, reset, dim, brightCyan, dim, brightCyan, dim, brightCyan, dim, brightCyan, dim, brightCyan, dim, reset)
	fmt.Printf("  %s%s │                                                          │ %s\n", cyan, bold, reset)
	fmt.Printf("  %s%s ╰──────────────────────────────────────────────────────────╯ %s\n", cyan, bold, reset)
	fmt.Println()
}

func (r *Reporter) PrintModuleHeader(module string, dirPath string) {
	fmt.Printf("  %s%s━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━%s\n", brightCyan, bold, reset)
	fmt.Printf("  %s%s  ▸ Module: %s%s%s%s  %s(%s)%s\n", brightCyan, bold, brightWhite, bold, module, reset, dim, dirPath, reset)
	fmt.Printf("  %s%s━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━%s\n", brightCyan, bold, reset)
	fmt.Println()
}

func (r *Reporter) StartSuite(name string) {
	if r.current != nil {
		r.endSuite()
	}

	r.current = &SuiteResult{
		Name:      name,
		Module:    r.currentModule,
		StartTime: time.Now(),
	}

	fmt.Printf("  %s%s▸%s %s%s%s\n", cyan, bold, reset, bold, name, reset)
	fmt.Printf("  %s%s%s\n", dim, strings.Repeat("─", 60), reset)
}

func (r *Reporter) LogTest(name string, status Status, message string, duration time.Duration) {
	r.LogTestDetailed(name, status, message, duration, nil)
}

func (r *Reporter) LogTestDetailed(name string, status Status, message string, duration time.Duration, issues []IssueDetail) {
	if r.current == nil {
		return
	}

	result := TestResult{
		Name:     name,
		Status:   status,
		Message:  message,
		Duration: duration,
		Issues:   issues,
	}
	r.current.Results = append(r.current.Results, result)

	var icon string
	switch status {
	case StatusPass:
		icon = fmt.Sprintf("%s%s✓%s", brightGreen, bold, reset)
		r.totalPass++
	case StatusFail:
		icon = fmt.Sprintf("%s%s✗%s", brightRed, bold, reset)
		r.totalFail++
	case StatusWarn:
		icon = fmt.Sprintf("%s%s●%s", brightYellow, bold, reset)
		r.totalWarn++
	case StatusInfo:
		icon = fmt.Sprintf("%s%s◆%s", brightCyan, dim, reset)
	}

	durStr := fmt.Sprintf("%s%.1fms%s", dim, float64(duration.Microseconds())/1000.0, reset)
	if duration >= time.Second {
		durStr = fmt.Sprintf("%s%.1fs%s", dim, duration.Seconds(), reset)
	}

	nameWidth := 50
	displayName := name
	if len(displayName) > nameWidth {
		displayName = displayName[:nameWidth-3] + "..."
	}

	padding := nameWidth - len(stripAnsi(displayName))
	if padding < 1 {
		padding = 1
	}

	fmt.Printf("    %s %s%-*s%s %s %s\n", icon, white, padding, displayName, reset, durStr, r.statusLabel(status))

	// Show message
	if message != "" {
		wrapped := wrapText(message, 68)
		for _, line := range wrapped {
			fmt.Printf("      %s%s%s\n", dim, line, reset)
		}
	}

	// Show detailed issues
	if len(issues) > 0 {
		for _, issue := range issues {
			r.LogIssueDetail(issue)
		}
	}
}

func (r *Reporter) LogIssueDetail(issue IssueDetail) {
	var icon string
	switch issue.Severity {
	case "error":
		icon = fmt.Sprintf("%s%s✗%s", brightRed, bold, reset)
	case "warning":
		icon = fmt.Sprintf("%s%s●%s", brightYellow, bold, reset)
	default:
		icon = fmt.Sprintf("%s%s◆%s", brightCyan, dim, reset)
	}

	// Line number
	loc := ""
	if issue.Line > 0 {
		loc = fmt.Sprintf("%sL%d%s ", dim, issue.Line, reset)
		if issue.Column > 0 {
			loc = fmt.Sprintf("%sL%d:%d%s ", dim, issue.Line, issue.Column, reset)
		}
	}

	fmt.Printf("      %s %s%s%s%s", icon, loc, brightWhite, issue.Message, reset)

	if issue.Context != "" {
		fmt.Printf("  %s│%s %s", dim, reset, issue.Context)
	}
	fmt.Println()

	if issue.Suggest != "" {
		fmt.Printf("        %s%s→ fix:%s %s%s%s\n", dim, brightGreen, reset, italic, issue.Suggest, reset)
	}
}

func (r *Reporter) LogProgress(current, total int, name string) {
	percent := float64(current) / float64(total) * 100
	barWidth := 30
	filled := int(float64(barWidth) * percent / 100)
	empty := barWidth - filled

	filledStr := strings.Repeat("█", filled)
	emptyStr := strings.Repeat("░", empty)

	nameDisplay := name
	if len(nameDisplay) > 20 {
		nameDisplay = nameDisplay[:17] + "..."
	}

	fmt.Printf("\r    %s%s%s%s %s%-20s%s %s%3.0f%%%s",
		brightCyan, filledStr, dim, emptyStr,
		brightWhite, nameDisplay, reset,
		brightCyan, percent, reset)

	if current == total {
		fmt.Println()
	}
}

func (r *Reporter) endSuite() {
	if r.current == nil {
		return
	}

	r.current.EndTime = time.Now()
	duration := r.current.EndTime.Sub(r.current.StartTime)

	passed := 0
	failed := 0
	warned := 0
	totalIssues := 0
	for _, res := range r.current.Results {
		switch res.Status {
		case StatusPass:
			passed++
		case StatusFail:
			failed++
		case StatusWarn:
			warned++
		}
		totalIssues += len(res.Issues)
	}

	total := len(r.current.Results)

	fmt.Printf("  %s%s%s\n", dim, strings.Repeat("─", 60), reset)

	var scoreColor string
	score := 100.0
	if total > 0 {
		score = float64(passed) / float64(total) * 100
	}
	switch {
	case score >= 90:
		scoreColor = brightGreen
	case score >= 70:
		scoreColor = brightYellow
	default:
		scoreColor = brightRed
	}

	parts := []string{}
	parts = append(parts, fmt.Sprintf("%s%d/%d passed%s", brightGreen, passed, total, reset))
	if warned > 0 {
		parts = append(parts, fmt.Sprintf("%s%d warnings%s", brightYellow, warned, reset))
	}
	if failed > 0 {
		parts = append(parts, fmt.Sprintf("%s%d failed%s", brightRed, failed, reset))
	}
	if totalIssues > 0 {
		parts = append(parts, fmt.Sprintf("%s%d issue details%s", brightCyan, totalIssues, reset))
	}

	durStr := duration.Round(time.Millisecond).String()
	if duration < time.Second {
		durStr = fmt.Sprintf("%dms", duration.Milliseconds())
	}

	fmt.Printf("    %s%s%s %s %s\n",
		scoreColor, bold, scoreStr(score), reset,
		fmt.Sprintf("%s%s%s", dim, durStr, reset))
	fmt.Printf("    %s\n", strings.Join(parts, fmt.Sprintf("  %s·%s  ", dim, reset)))
	fmt.Println()
	r.current = nil
}

func (r *Reporter) PrintSummary() {
	r.endSuite()

	fmt.Println()
	fmt.Printf("  %s%s ╔══════════════════════════════════════════════════════════╗ %s\n", cyan, bold, reset)
	fmt.Printf("  %s%s ║                  %sAnalysis Complete%s                     ║ %s\n", cyan, bold, reset, brightWhite, reset)
	fmt.Printf("  %s%s ╚══════════════════════════════════════════════════════════╝ %s\n", cyan, bold, reset)
	fmt.Println()

	totalTests := r.totalPass + r.totalFail + r.totalWarn
	var score float64
	if totalTests > 0 {
		score = float64(r.totalPass) / float64(totalTests) * 100
	}

	var scoreColor string
	switch {
	case score >= 90:
		scoreColor = brightGreen
	case score >= 70:
		scoreColor = brightYellow
	default:
		scoreColor = brightRed
	}

	fmt.Printf("    %s%-20s%s %s%s%d%s\n", bold, "Total Tests", reset, brightWhite, bold, totalTests, reset)
	fmt.Printf("    %s%-20s%s %s%s%d%s\n", bold, "Passed", reset, brightGreen, bold, r.totalPass, reset)
	fmt.Printf("    %s%-20s%s %s%s%d%s\n", bold, "Failed", reset, brightRed, bold, r.totalFail, reset)
	fmt.Printf("    %s%-20s%s %s%s%d%s\n", bold, "Warnings", reset, brightYellow, bold, r.totalWarn, reset)

	fmt.Println()
	barWidth := 40
	filled := int(float64(barWidth) * score / 100)
	empty := barWidth - filled
	bar := brightCyan + strings.Repeat("█", filled) + reset + dim + strings.Repeat("░", empty) + reset
	scoreLabel := fmt.Sprintf("%s%.0f%%%s", scoreColor, score, reset)
	fmt.Printf("    %sScore%s  %s %s\n", bold, reset, bar, scoreLabel)

	fmt.Println()
	if r.totalFail == 0 {
		fmt.Printf("    %s%s  All checks passed. Templates are production-ready.%s\n", brightGreen, bold, reset)
	} else {
		fmt.Printf("    %s%s  %d check(s) failed. Review the issues above.%s\n", brightRed, bold, r.totalFail, reset)
	}
	fmt.Println()
}

func (r *Reporter) HasFailures() bool {
	return r.totalFail > 0
}

func (r *Reporter) statusLabel(status Status) string {
	switch status {
	case StatusPass:
		return fmt.Sprintf("%s%sPASS%s", brightGreen, bold, reset)
	case StatusFail:
		return fmt.Sprintf("%s%sFAIL%s", brightRed, bold, reset)
	case StatusWarn:
		return fmt.Sprintf("%s%sWARN%s", brightYellow, bold, reset)
	case StatusInfo:
		return fmt.Sprintf("%s%sINFO%s", brightCyan, dim, reset)
	default:
		return ""
	}
}

func scoreStr(score float64) string {
	return fmt.Sprintf("%5.0f%%", score)
}

func wrapText(text string, maxWidth int) []string {
	if len(text) <= maxWidth {
		return []string{text}
	}

	var lines []string
	for len(text) > maxWidth {
		idx := strings.LastIndex(text[:maxWidth], " ")
		if idx == -1 {
			idx = maxWidth
		}
		lines = append(lines, text[:idx])
		text = text[idx:]
		if len(text) > 0 && text[0] == ' ' {
			text = text[1:]
		}
	}
	if len(text) > 0 {
		lines = append(lines, text)
	}
	return lines
}

func stripAnsi(str string) string {
	result := ""
	inEscape := false
	for _, ch := range str {
		if ch == '\033' {
			inEscape = true
			continue
		}
		if inEscape {
			if (ch >= 'A' && ch <= 'Z') || (ch >= 'a' && ch <= 'z') {
				inEscape = false
			}
			continue
		}
		result += string(ch)
	}
	return result
}
