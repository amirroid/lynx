package main

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"

	"lynx/internal/config"
	"lynx/internal/reporter"
	"lynx/internal/runner"
)

// stringList is a repeatable flag that collects multiple string values.
type stringList []string

func (s *stringList) String() string {
	return fmt.Sprintf("%v", []string(*s))
}

func (s *stringList) Set(value string) error {
	*s = append(*s, value)
	return nil
}

func main() {
	configPath := flag.String("config", "", "Path to configuration file")
	projectRoot := flag.String("project", ".", "Path to KtorAdmin project root")
	staticDir := flag.String("static-dir", "", "Path to the static resources directory (overrides config)")
	moduleName := flag.String("module", "", "Name for the module provided via -template-dir (defaults to the directory name)")

	var templateDirs stringList
	flag.Var(&templateDirs, "template-dir", "Path to a template directory to check. Repeatable to check multiple custom modules.")

	flag.Parse()

	var cfg *config.Config
	var err error

	if *configPath != "" {
		cfg, err = config.Load(*configPath)
		if err != nil {
			fmt.Fprintf(os.Stderr, "  Failed to load config: %v\n", err)
			cfg = nil
		}
	}

	if cfg == nil {
		cfg = config.DefaultConfig()
	}

	absRoot, _ := filepath.Abs(*projectRoot)

	// Custom module(s) provided on the command line take precedence and make
	// the run fully dynamic: any path and any module name can be checked.
	if len(templateDirs) > 0 {
		for i, dir := range templateDirs {
			abs := dir
			if !filepath.IsAbs(abs) {
				abs = filepath.Join(absRoot, dir)
			}
			name := ""
			// Only apply -module to the first directory; the rest fall back
			// to their directory base name.
			if i == 0 {
				name = *moduleName
			}
			cfg.Modules = append(cfg.Modules, config.Module{Name: name, Dir: abs})
		}
	} else if len(cfg.AllModules()) == 0 {
		// No config-provided modules and nothing on the command line: fall back
		// to the default KtorAdmin template location.
		cfg.TemplateDir = filepath.Join(absRoot, "KtorAdminLibrary", "src", "main", "resources", "templates", "ktor_admin")
	}

	// Static dir resolution: CLI flag > config value > project default.
	if *staticDir != "" {
		abs := *staticDir
		if !filepath.IsAbs(abs) {
			abs = filepath.Join(absRoot, abs)
		}
		cfg.StaticDir = abs
	} else if cfg.StaticDir == "" || !filepath.IsAbs(cfg.StaticDir) {
		cfg.StaticDir = filepath.Join(absRoot, "KtorAdminLibrary", "src", "main", "resources", "static")
	}

	rpt := reporter.NewReporter()
	r := runner.New(cfg, rpt)

	if err := r.Run(); err != nil {
		fmt.Fprintf(os.Stderr, "  Error: %v\n", err)
		os.Exit(1)
	}

	if rpt.HasFailures() {
		os.Exit(1)
	}
}
