package config

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
)

type TemplateConfig struct {
	Name     string   `json:"name"`
	Path     string   `json:"path"`
	Type     string   `json:"type"` // "list", "upsert", "nosql_upsert", "dashboard", "login"
	Requires []string `json:"requires"`
}

// Module describes a named template module with its own directory.
// This allows checking any custom module living in an arbitrary path.
type Module struct {
	Name string `json:"name"`
	Dir  string `json:"dir"`
}

type Config struct {
	TemplateDir  string           `json:"template_dir"`
	TemplateDirs []string         `json:"template_dirs"`
	Modules      []Module         `json:"modules"`
	StaticDir    string           `json:"static_dir"`
	Templates    []TemplateConfig `json:"templates"`
	Checks       CheckConfig      `json:"checks"`
}

type CheckConfig struct {
	ValidateHTML  bool `json:"validate_html"`
	ValidateRefs  bool `json:"validate_refs"`
	ValidateCSS   bool `json:"validate_css"`
	ValidateJS    bool `json:"validate_js"`
	ValidateForms bool `json:"validate_forms"`
	ValidateLinks bool `json:"validate_links"`
	ValidateCSRF  bool `json:"validate_csrf"`
	ValidateA11y  bool `json:"validate_a11y"`
}

func Load(path string) (*Config, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read config: %w", err)
	}

	var cfg Config
	if err := json.Unmarshal(data, &cfg); err != nil {
		return nil, fmt.Errorf("parse config: %w", err)
	}

	if err := cfg.resolvePaths(filepath.Dir(path)); err != nil {
		return nil, err
	}

	return &cfg, nil
}

func (c *Config) resolvePaths(baseDir string) error {
	// Resolve single template_dir
	if c.TemplateDir != "" && !filepath.IsAbs(c.TemplateDir) {
		c.TemplateDir = filepath.Join(baseDir, c.TemplateDir)
	}

	// Resolve template_dirs array
	for i, dir := range c.TemplateDirs {
		if !filepath.IsAbs(dir) {
			c.TemplateDirs[i] = filepath.Join(baseDir, dir)
		}
	}

	// Resolve module dirs
	for i := range c.Modules {
		if c.Modules[i].Dir != "" && !filepath.IsAbs(c.Modules[i].Dir) {
			c.Modules[i].Dir = filepath.Join(baseDir, c.Modules[i].Dir)
		}
	}

	// Resolve static_dir
	if c.StaticDir != "" && !filepath.IsAbs(c.StaticDir) {
		c.StaticDir = filepath.Join(baseDir, c.StaticDir)
	}

	return nil
}

// AllModules returns all unique modules to analyze, merging template_dir,
// template_dirs and the named modules list. Module names default to the
// directory base name unless explicitly provided via the modules list.
func (c *Config) AllModules() []Module {
	seen := map[string]bool{}
	var modules []Module

	add := func(name, dir string) {
		if dir == "" || seen[dir] {
			return
		}
		seen[dir] = true
		if name == "" {
			name = TemplateDirName(dir)
		}
		modules = append(modules, Module{Name: name, Dir: dir})
	}

	add("", c.TemplateDir)
	for _, dir := range c.TemplateDirs {
		add("", dir)
	}
	for _, m := range c.Modules {
		add(m.Name, m.Dir)
	}

	return modules
}

// TemplateDirName returns a human-readable name for a template directory.
// e.g. "KtorAdminLibrary/src/main/resources/templates/ktor_admin" -> "ktor_admin"
func TemplateDirName(dir string) string {
	return filepath.Base(dir)
}

func DefaultConfig() *Config {
	return &Config{
		Checks: CheckConfig{
			ValidateHTML:  true,
			ValidateRefs:  true,
			ValidateCSS:   true,
			ValidateJS:    true,
			ValidateForms: true,
			ValidateLinks: true,
			ValidateCSRF:  true,
			ValidateA11y:  true,
		},
	}
}
