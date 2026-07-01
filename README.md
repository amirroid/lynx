# Lynx — KtorAdmin Template Tester

Lynx is a small, dependency-free Go CLI that statically analyzes
[KtorAdmin](https://github.com/amirroid/KtorAdmin) Velocity templates and their static assets, catching
issues **before they reach production**.

It runs a series of checks over every `.vm` template it discovers:

- **Velocity syntax** — unclosed/orphaned directives, unreachable code, deprecated syntax
- **HTML structure** — doctype, charset, viewport, table/form structure
- **CSS / JS / image references** — broken links to the static directory
- **CSRF protection** — forms that modify state without a CSRF token
- **Form structure** — multipart/method mismatches, missing `action`
- **Accessibility (a11y)** — missing `alt`, `lang`, label associations, heading hierarchy
- **Cross-template consistency** — shared layout components across templates

## Requirements

- Go 1.26+

## Building

```bash
cd lynx
go build -o lynx ./cmd/lynx
```

This produces a `lynx` binary in the current directory.

## Usage

Lynx is **fully dynamic**: you can point it at any project, any template
directory, and give any module a custom name. Nothing is hard-coded — the
defaults below only apply when you don't provide an override.

### Analyze the default KtorAdmin templates

```bash
./lynx -project ..
```

When no `-config` and no `-template-dir` are given, Lynx falls back to the
default location `KtorAdminLibrary/src/main/resources/templates/ktor_admin`
relative to the `-project` root.

### Analyze a custom path and custom module (dynamic)

Use `-template-dir` to point at any folder and `-module` to label it:

```bash
./lynx -project .. \
       -template-dir templates/fluent/src/main/resources/templates/fluent_admin \
       -module fluent_admin
```

`-template-dir` is **repeatable** to check several custom modules in one run
(the `-module` name applies to the first one; the rest are named after their
directory):

```bash
./lynx -project .. \
       -template-dir path/to/module_a \
       -template-dir path/to/module_b
```

Paths may be absolute, or relative to the `-project` root.

### Analyze via a config file

```bash
./lynx -config config.json
```

## Command-line flags

| Flag            | Default  | Description                                                                               |
|-----------------|----------|-------------------------------------------------------------------------------------------|
| `-config`       | *(none)* | Path to a JSON configuration file.                                                        |
| `-project`      | `.`      | Path to the KtorAdmin project root; relative paths resolve against it.                    |
| `-template-dir` | *(none)* | Template directory to check. Repeatable for multiple modules.                             |
| `-module`       | *(none)* | Name for the module given via the first `-template-dir` (defaults to the directory name). |
| `-static-dir`   | *(none)* | Static resources directory used for reference validation.                                 |

CLI flags take precedence over values from the config file.

## Configuration file

```json
{
  "template_dir": "KtorAdminLibrary/src/main/resources/templates/ktor_admin",
  "template_dirs": [
    "KtorAdminLibrary/src/main/resources/templates/ktor_admin",
    "templates/fluent/src/main/resources/templates/fluent_admin"
  ],
  "modules": [
    { "name": "custom_admin", "dir": "path/to/custom/templates" }
  ],
  "static_dir": "KtorAdminLibrary/src/main/resources/static",
  "checks": {
    "validate_html": true,
    "validate_refs": true,
    "validate_css": true,
    "validate_js": true,
    "validate_forms": true,
    "validate_links": true,
    "validate_csrf": true,
    "validate_a11y": true
  }
}
```

- `template_dir` / `template_dirs` — directories whose module name is derived
  from the folder name.
- `modules` — named modules (`name` + `dir`) for full control over labeling,
  ideal for custom paths.
- `static_dir` — where CSS/JS/image references are resolved.
- `checks` — toggle individual analyzers on/off.

Relative paths in the config are resolved against the config file's directory.

## Exit codes

- `0` — all checks passed (warnings/info do not fail the run).
- `1` — one or more checks failed, or a fatal error occurred.

This makes Lynx suitable for use in CI pipelines.

## Project layout

```
lynx/
├── cmd/lynx/          # CLI entry point
└── internal/
    ├── config/        # Configuration loading & module resolution
    ├── runner/        # Orchestrates the analyzers per module
    ├── analyzer/
    │   ├── velocity/  # Velocity template syntax analysis
    │   ├── html/      # HTML structure analysis
    │   └── refs/      # CSS/JS/image reference validation
    └── reporter/      # Formatted terminal reporting
```
