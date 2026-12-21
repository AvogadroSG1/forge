package scaffold

import (
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"

	"forge"
	"forge/internal/project"
)

func TestWriterComposesCommonVanillaAndOverlayAssets(t *testing.T) {
	t.Parallel()

	tempDir := t.TempDir()
	assets := fstest.MapFS{
		"templates/common/AGENTS.md.tmpl":                             {Data: []byte("Project {{.ProjectName}}\n")},
		"templates/common/gitignore.base":                             {Data: []byte(".DS_Store\n")},
		"templates/common/claude/settings.local.json.tmpl":            {Data: []byte("{\"project\":\"{{.ProjectName}}\"}\n")},
		"templates/common/forge/hooks/secret-scan.sh":                 {Data: []byte("#!/usr/bin/env bash\n")},
		"templates/common/codex/hooks.json":                           {Data: []byte("{\"hooks\":{}}\n")},
		"templates/gitignore/Go.gitignore":                            {Data: []byte("bin/\n")},
		"templates/golden/go-cli-cobra/main.go.tmpl":                  {Data: []byte("package main\n\nconst Name = \"{{.ProjectName}}\"\n")},
		"templates/golden/go-cli-cobra/.forge-overlay/main.go":        {Data: []byte("package main\n\nconst Overlay = true\n")},
		"templates/golden/go-cli-cobra/.forge-overlay/README.md.tmpl": {Data: []byte("# {{.ProjectName}}\n")},
	}

	vars, err := project.ResolveVariables(project.Input{
		ProjectName: "Sample App",
		Language:    "go",
		ProjectType: "cli",
		Stack:       "go-cli-cobra",
		AuthorName:  "Ada Lovelace",
		AuthorEmail: "ada@example.com",
		Remote:      project.RemoteNone,
	})
	if err != nil {
		t.Fatalf("ResolveVariables() error = %v", err)
	}

	writer := Writer{Assets: assets}
	if err := writer.Write(tempDir, vars); err != nil {
		t.Fatalf("Write() error = %v", err)
	}

	assertFileContains(t, filepath.Join(tempDir, "AGENTS.md"), "Project Sample App")
	assertFileContains(t, filepath.Join(tempDir, "README.md"), "# Sample App")
	assertFileContains(t, filepath.Join(tempDir, "main.go"), "const Overlay = true")
	assertFileContains(t, filepath.Join(tempDir, ".gitignore"), ".DS_Store")
	assertFileContains(t, filepath.Join(tempDir, ".gitignore"), "# ===== go gitignore =====")
	assertFileContains(t, filepath.Join(tempDir, ".gitignore"), "bin/")
	if _, err := os.Lstat(filepath.Join(tempDir, "gitignore.base")); !os.IsNotExist(err) {
		t.Fatalf("gitignore.base must be merged into .gitignore, not copied to the repo root (Lstat err = %v)", err)
	}

	linkTarget, err := os.Readlink(filepath.Join(tempDir, "CLAUDE.md"))
	if err != nil {
		t.Fatalf("Readlink() error = %v", err)
	}
	if linkTarget != "AGENTS.md" {
		t.Fatalf("CLAUDE.md link target = %q, want %q", linkTarget, "AGENTS.md")
	}

	info, err := os.Stat(filepath.Join(tempDir, ".forge", "hooks", "secret-scan.sh"))
	if err != nil {
		t.Fatalf("Stat() error = %v", err)
	}
	if info.Mode().Perm() != 0o755 {
		t.Fatalf("secret-scan.sh mode = %#o, want %#o", info.Mode().Perm(), fs.FileMode(0o755))
	}
}

func TestWriterFailsBeforeWritingPartialTemplatesOnMissingVariables(t *testing.T) {
	t.Parallel()

	tempDir := t.TempDir()
	assets := fstest.MapFS{
		"templates/common/gitignore.base":              {Data: []byte(".DS_Store\n")},
		"templates/common/AGENTS.md.tmpl":              {Data: []byte("{{.Undefined}}\n")},
		"templates/gitignore/Go.gitignore":             {Data: []byte("bin/\n")},
		"templates/golden/go-cli-cobra/main.go":        {Data: []byte("package main\n")},
		"templates/common/forge/hooks/secret-scan.sh":  {Data: []byte("#!/usr/bin/env bash\n")},
		"templates/common/codex/hooks.json":            {Data: []byte("{\"hooks\":{}}\n")},
	}

	writer := Writer{Assets: assets}
	err := writer.Write(tempDir, project.Variables{
		ProjectName: "Broken",
		Language:    "go",
		Stack:       "go-cli-cobra",
	})
	if err == nil || !strings.Contains(err.Error(), "Undefined") {
		t.Fatalf("Write() error = %v, want missing key error", err)
	}

	if _, statErr := os.Stat(filepath.Join(tempDir, "AGENTS.md")); !os.IsNotExist(statErr) {
		t.Fatalf("AGENTS.md stat error = %v, want not exists", statErr)
	}
}

func TestWriterRendersPythonPackageFromEmbeddedTemplates(t *testing.T) {
	t.Parallel()

	tempDir := t.TempDir()
	vars, err := project.ResolveVariables(project.Input{
		ProjectName: "My Cool API",
		Language:    "python",
		ProjectType: "cli",
		Stack:       "python-cli-typer",
		AuthorName:  "Ada Lovelace",
		AuthorEmail: "ada@example.com",
		Remote:      project.RemoteNone,
	})
	if err != nil {
		t.Fatalf("ResolveVariables() error = %v", err)
	}

	writer := Writer{Assets: forge.Assets()}
	if err := writer.Write(tempDir, vars); err != nil {
		t.Fatalf("Write() error = %v", err)
	}

	assertFileContains(t, filepath.Join(tempDir, "pyproject.toml"), `name = "my_cool_api"`)
	assertFileContains(t, filepath.Join(tempDir, "README.md"), "# My Cool API")
	assertFileContains(t, filepath.Join(tempDir, "CONTEXT.md"), "# Context")
	assertFileContains(t, filepath.Join(tempDir, "docs", "adr", "0000-template.md"), "# ADR 0000")

	manifestPath := filepath.Join(tempDir, ".claude", "skill-manifest.json")
	if _, statErr := os.Stat(manifestPath); !os.IsNotExist(statErr) {
		t.Fatalf("skill-manifest.json stat error = %v, want not exists (seed skills are rendered in memory, not scaffolded)", statErr)
	}

	// Verify package directory is rendered (not literal app/ or {{.PythonPackage}}/)
	pkgDir := filepath.Join(tempDir, "src", "my_cool_api")
	if _, err := os.Stat(pkgDir); err != nil {
		t.Fatalf("expected rendered package dir %q to exist: %v", pkgDir, err)
	}
	initFile := filepath.Join(pkgDir, "__init__.py")
	if _, err := os.Stat(initFile); err != nil {
		t.Fatalf("expected %q to exist: %v", initFile, err)
	}

	// Verify literal app/ does NOT exist
	literalApp := filepath.Join(tempDir, "src", "app")
	if _, err := os.Stat(literalApp); err == nil {
		t.Fatal("literal src/app/ directory should not exist after rendering")
	}

	// Verify literal template expression does NOT exist in output
	templateLiteral := filepath.Join(tempDir, "src", "{{.PythonPackage}}")
	if _, err := os.Stat(templateLiteral); err == nil {
		t.Fatal("literal {{.PythonPackage}} directory should not exist in output")
	}
}

// The root command's name is what help output and generated shell completions
// register under, so it has to be the repo's own name, not a fixed one.
func TestWriterNamesCobraRootCommandAfterRepoSlug(t *testing.T) {
	t.Parallel()

	tempDir := t.TempDir()
	vars, err := project.ResolveVariables(project.Input{
		ProjectName: "Sesame Street Reader",
		Language:    "go",
		ProjectType: "cli",
		Stack:       "go-cli-cobra",
		AuthorName:  "Ada Lovelace",
		AuthorEmail: "ada@example.com",
		Remote:      project.RemoteNone,
	})
	if err != nil {
		t.Fatalf("ResolveVariables() error = %v", err)
	}

	if err := (Writer{Assets: forge.Assets()}).Write(tempDir, vars); err != nil {
		t.Fatalf("Write() error = %v", err)
	}

	assertFileContains(t, filepath.Join(tempDir, "cmd", "root.go"), `Use:          "sesame-street-reader",`)
}

func TestWriterTyperScriptsHaveNoDuplicateAppEntry(t *testing.T) {
	t.Parallel()

	render := func(t *testing.T, packageOverride string) string {
		t.Helper()

		tempDir := t.TempDir()
		vars, err := project.ResolveVariables(project.Input{
			ProjectName:           "My Cool CLI",
			Language:              "python",
			ProjectType:           "cli",
			Stack:                 "python-cli-typer",
			AuthorName:            "Ada Lovelace",
			AuthorEmail:           "ada@example.com",
			Remote:                project.RemoteNone,
			PythonPackageOverride: packageOverride,
		})
		if err != nil {
			t.Fatalf("ResolveVariables() error = %v", err)
		}
		if err := (Writer{Assets: forge.Assets()}).Write(tempDir, vars); err != nil {
			t.Fatalf("Write() error = %v", err)
		}
		return readFile(t, filepath.Join(tempDir, "pyproject.toml"))
	}

	// scriptLines returns the key lines of the [project.scripts] table.
	scriptLines := func(pyproject string) []string {
		var lines []string
		inScripts := false
		for _, line := range strings.Split(pyproject, "\n") {
			switch {
			case strings.HasPrefix(line, "["):
				inScripts = strings.TrimSpace(line) == "[project.scripts]"
			case inScripts && strings.TrimSpace(line) != "":
				lines = append(lines, line)
			}
		}
		return lines
	}

	t.Run("package named app", func(t *testing.T) {
		t.Parallel()

		lines := scriptLines(render(t, "app"))
		if len(lines) != 1 || !strings.HasPrefix(lines[0], "app = ") {
			t.Fatalf("[project.scripts] lines = %q, want exactly one `app = ` line", lines)
		}
	})

	t.Run("package with another name", func(t *testing.T) {
		t.Parallel()

		lines := scriptLines(render(t, "my_cool_cli"))
		var hasApp, hasPackage bool
		for _, line := range lines {
			hasApp = hasApp || strings.HasPrefix(line, "app = ")
			hasPackage = hasPackage || strings.HasPrefix(line, "my_cool_cli = ")
		}
		if len(lines) != 2 || !hasApp || !hasPackage {
			t.Fatalf("[project.scripts] lines = %q, want one `app = ` and one `my_cool_cli = ` line", lines)
		}
	})
}

func TestWriterRendersPythonFastAPIPackageDirectory(t *testing.T) {
	t.Parallel()

	tempDir := t.TempDir()
	vars, err := project.ResolveVariables(project.Input{
		ProjectName: "Cost Investigator",
		Language:    "python",
		ProjectType: "service",
		Stack:       "python-fastapi",
		AuthorName:  "Ada Lovelace",
		AuthorEmail: "ada@example.com",
		Remote:      project.RemoteNone,
	})
	if err != nil {
		t.Fatalf("ResolveVariables() error = %v", err)
	}

	writer := Writer{Assets: forge.Assets()}
	if err := writer.Write(tempDir, vars); err != nil {
		t.Fatalf("Write() error = %v", err)
	}

	// Package directory uses derived name
	pkgDir := filepath.Join(tempDir, "cost_investigator")
	if _, err := os.Stat(pkgDir); err != nil {
		t.Fatalf("expected package dir %q: %v", pkgDir, err)
	}
	assertFileContains(t, filepath.Join(pkgDir, "__init__.py"), "")

	// No literal app/ directory
	if _, err := os.Stat(filepath.Join(tempDir, "app")); err == nil {
		t.Fatal("literal app/ should not exist")
	}

	// pyproject.toml references the package name
	assertFileContains(t, filepath.Join(tempDir, "pyproject.toml"), `packages = ["cost_investigator"]`)

	// test file has correct import
	assertFileContains(t, filepath.Join(tempDir, "tests", "test_health.py"), "from cost_investigator.main import app")
}

func TestWriterScaffoldsOtelStackAssets(t *testing.T) {
	t.Parallel()

	tempDir := t.TempDir()
	vars, err := project.ResolveVariables(project.Input{
		ProjectName: "Sample App",
		Language:    "go",
		ProjectType: "cli",
		Stack:       "go-cli-cobra",
		AuthorName:  "Ada Lovelace",
		AuthorEmail: "ada@example.com",
		Remote:      project.RemoteNone,
	})
	if err != nil {
		t.Fatalf("ResolveVariables() error = %v", err)
	}

	writer := Writer{Assets: forge.Assets()}
	if err := writer.Write(tempDir, vars); err != nil {
		t.Fatalf("Write() error = %v", err)
	}

	miseOtelPath := filepath.Join(tempDir, ".config", "mise", "conf.d", "otel.toml")
	assertFileContains(t, miseOtelPath, "OTEL_EXPORTER_OTLP_ENDPOINT")
	assertFileContains(t, miseOtelPath, "OTEL_EXPORTER_OTLP_TRACES_ENDPOINT")
	assertFileContains(t, miseOtelPath, "OTEL_EXPORTER_OTLP_METRICS_ENDPOINT")
	assertFileContains(t, miseOtelPath, "OTEL_EXPORTER_OTLP_LOGS_ENDPOINT")
	assertFileContains(t, miseOtelPath, "VITE_OTEL_EXPORTER_OTLP_ENDPOINT")
	assertFileContains(t, miseOtelPath, "[tasks.otel]")
	assertFileContains(t, miseOtelPath, `alias = "otel:up"`)
	assertFileContains(t, miseOtelPath, `[tasks."otel:down"]`)
	assertFileContains(t, miseOtelPath, `[tasks."otel:status"]`)
	assertFileContains(t, miseOtelPath, `[tasks."otel:logs"]`)

	composePath := filepath.Join(tempDir, ".otel", "compose.yaml")
	assertFileContains(t, composePath, "restart: unless-stopped")
	assertFileContains(t, composePath, "image: mcr.microsoft.com/dotnet/aspire-dashboard:13.6.5@sha256:e2b7cf9a4ead932de46c6fa2a289c7d6159cfcf06a51aa65f38253a8fae75407")
	assertFileContains(t, composePath, "container_name: forge-otel-dashboard")
	assertFileContains(t, composePath, `DOTNET_DASHBOARD_UNSECURED_ALLOW_ANONYMOUS: "true"`)
	assertFileContains(t, composePath, `"127.0.0.1:18888:18888"`)
	assertFileContains(t, composePath, "condition: service_started")
	compose := readFile(t, composePath)
	for _, forbidden := range []string{"127.0.0.1:18889:", "127.0.0.1:18890:"} {
		if strings.Contains(compose, forbidden) {
			t.Errorf("%s publishes Aspire OTLP port via %q", composePath, forbidden)
		}
	}

	collectorPath := filepath.Join(tempDir, ".otel", "collector.yaml")
	assertFileContains(t, collectorPath, "otlphttp/aspire:")
	assertFileContains(t, collectorPath, "endpoint: http://otel-dashboard:18890")
	assertFileContains(t, collectorPath, "compression: none")
	assertFileContains(t, collectorPath, "exporters: [debug, file/traces, otlphttp/aspire]")
	assertFileContains(t, collectorPath, "exporters: [debug, file/metrics, otlphttp/aspire]")
	assertFileContains(t, collectorPath, "exporters: [debug, file/logs, otlphttp/aspire]")
}

func TestWriterRendersCSharpNamespaceIntoProjectFile(t *testing.T) {
	t.Parallel()

	tempDir := t.TempDir()
	vars, err := project.ResolveVariables(project.Input{
		ProjectName: "My Cool API",
		Language:    "csharp",
		ProjectType: "cli",
		Stack:       "csharp-cli",
		AuthorName:  "Ada Lovelace",
		AuthorEmail: "ada@example.com",
		Remote:      project.RemoteNone,
	})
	if err != nil {
		t.Fatalf("ResolveVariables() error = %v", err)
	}

	writer := Writer{Assets: forge.Assets()}
	if err := writer.Write(tempDir, vars); err != nil {
		t.Fatalf("Write() error = %v", err)
	}

	projectFile := filepath.Join(tempDir, "Project.csproj")
	assertFileContains(t, projectFile, "<AssemblyName>MyCoolApi</AssemblyName>")
	assertFileContains(t, projectFile, "<RootNamespace>MyCoolApi</RootNamespace>")
}

func TestWriterAllowsGitDirectoryFromPreinitializedRepo(t *testing.T) {
	t.Parallel()

	tempDir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(tempDir, ".git"), 0o755); err != nil {
		t.Fatalf("MkdirAll(.git) error = %v", err)
	}

	assets := fstest.MapFS{
		"templates/common/AGENTS.md.tmpl":              {Data: []byte("Project {{.ProjectName}}\n")},
		"templates/common/gitignore.base":              {Data: []byte(".DS_Store\n")},
		"templates/common/forge/hooks/secret-scan.sh":  {Data: []byte("#!/usr/bin/env bash\n")},
		"templates/common/codex/hooks.json":            {Data: []byte("{\"hooks\":{}}\n")},
		"templates/gitignore/Go.gitignore":             {Data: []byte("bin/\n")},
		"templates/golden/go-cli-cobra/main.go.tmpl":   {Data: []byte("package main\n")},
	}

	vars, err := project.ResolveVariables(project.Input{
		ProjectName: "Sample App",
		Language:    "go",
		ProjectType: "cli",
		Stack:       "go-cli-cobra",
		AuthorName:  "Ada Lovelace",
		AuthorEmail: "ada@example.com",
		Remote:      project.RemoteNone,
	})
	if err != nil {
		t.Fatalf("ResolveVariables() error = %v", err)
	}

	writer := Writer{Assets: assets}
	if err := writer.Write(tempDir, vars); err != nil {
		t.Fatalf("Write() error = %v", err)
	}

	assertFileContains(t, filepath.Join(tempDir, "AGENTS.md"), "Project Sample App")
}

func readFile(t *testing.T, path string) string {
	t.Helper()

	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("ReadFile(%s) error = %v", path, err)
	}

	return string(data)
}

func assertFileContains(t *testing.T, path string, want string) {
	t.Helper()

	data := readFile(t, path)
	if !strings.Contains(data, want) {
		t.Fatalf("%s does not contain %q:\n%s", path, want, data)
	}
}

func TestTemplateSecretScanMatchesSharedScanner(t *testing.T) {
	t.Parallel()

	shared := readFile(t, filepath.Join("..", "..", ".forge", "hooks", "secret-scan.sh"))
	template := readFile(t, filepath.Join("..", "..", "templates", "common", "forge", "hooks", "secret-scan.sh"))
	if template != shared {
		t.Fatalf("template secret scanner drifted from shared scanner")
	}
}

func TestWriterComposesFrontendFragmentUnderWeb(t *testing.T) {
	t.Parallel()

	tempDir := t.TempDir()
	assets := fstest.MapFS{
		"templates/common/AGENTS.md.tmpl":  {Data: []byte("Project {{.ProjectName}}\n")},
		"templates/common/gitignore.base":  {Data: []byte(".DS_Store\n")},
		"templates/gitignore/Go.gitignore": {Data: []byte("bin/\n")},
		"templates/gitignore/Node.gitignore": {
			Data: []byte("node_modules/\n"),
		},
		"templates/golden/go-api-chi/go.mod.tmpl": {Data: []byte("module {{.ModulePath}}\n")},
		"templates/golden/go-api-chi/.forge-overlay/mise.toml.tmpl": {
			Data: []byte("[tools]\ngo = \"1.26.4\"\n{{- if .Frontend }}\nnode = \"24\"\n\n[tasks.web-test]\nrun = \"npm --prefix web test\"\n{{- end }}\n"),
		},
		"templates/golden/vite-ts/package.json.tmpl": {Data: []byte("{\"name\": \"{{.NpmPackage}}\"}\n")},
		"templates/golden/vite-ts/src/counter.ts":    {Data: []byte("export {};\n")},
		"templates/golden/vite-ts/.forge-overlay/src/api/client.ts.tmpl": {
			Data: []byte("const base = '{{.APIBaseURL}}';\nexport default base;\n"),
		},
		"templates/golden/vite-ts/.forge-overlay/src/main.ts": {Data: []byte("export const overlay = true;\n")},
		"templates/golden/vite-ts/.forge-overlay/mise.toml":   {Data: []byte("[tools]\nnode = \"24\"\n")},
		"templates/golden/vite-ts/.forge-overlay/lefthook.yml": {
			Data: []byte("pre-commit:\n"),
		},
		"templates/golden/vite-ts/.forge-overlay/.github/workflows/ci.yml": {
			Data: []byte("name: ci\n"),
		},
	}

	vars, err := project.ResolveVariables(project.Input{
		ProjectName: "Full App",
		Language:    "go",
		ProjectType: "fullstack",
		Stack:       "go-api-chi",
		Frontend:    "vite-ts",
		AuthorName:  "Ada Lovelace",
		AuthorEmail: "ada@example.com",
		Remote:      project.RemoteNone,
	})
	if err != nil {
		t.Fatalf("ResolveVariables() error = %v", err)
	}

	writer := Writer{Assets: assets}
	if err := writer.Write(tempDir, vars); err != nil {
		t.Fatalf("Write() error = %v", err)
	}

	assertFileContains(t, filepath.Join(tempDir, "web", "package.json"), "\"name\": \"full-app\"")
	assertFileContains(t, filepath.Join(tempDir, "web", "src", "counter.ts"), "export {};")
	assertFileContains(t, filepath.Join(tempDir, "web", "src", "api", "client.ts"), "const base = 'http://localhost:8080';")
	assertFileContains(t, filepath.Join(tempDir, "web", "src", "main.ts"), "overlay = true")

	assertFileContains(t, filepath.Join(tempDir, "mise.toml"), "[tasks.web-test]")
	assertFileContains(t, filepath.Join(tempDir, "mise.toml"), "node = \"24\"")

	for _, forbidden := range []string{
		filepath.Join(tempDir, "web", "mise.toml"),
		filepath.Join(tempDir, "web", "lefthook.yml"),
		filepath.Join(tempDir, "web", ".github"),
	} {
		if _, err := os.Stat(forbidden); !os.IsNotExist(err) {
			t.Fatalf("fragment gate file %s should not exist (err = %v)", forbidden, err)
		}
	}

	gitignore, err := os.ReadFile(filepath.Join(tempDir, ".gitignore"))
	if err != nil {
		t.Fatalf("ReadFile(.gitignore) error = %v", err)
	}
	text := string(gitignore)
	goBanner := strings.Index(text, "# ===== go gitignore =====")
	nodeBanner := strings.Index(text, "# ===== node gitignore =====")
	if goBanner == -1 || nodeBanner == -1 || nodeBanner < goBanner {
		t.Fatalf(".gitignore sections out of order:\n%s", text)
	}
	if !strings.Contains(text, "node_modules/") {
		t.Fatalf(".gitignore missing node section:\n%s", text)
	}
	if strings.Contains(text, "<no value>") || strings.Contains(text, "{{") {
		t.Fatalf(".gitignore has template residue:\n%s", text)
	}
}

func TestWriterRendersStandaloneTypescriptStackWithNodeGitignore(t *testing.T) {
	t.Parallel()

	tempDir := t.TempDir()
	assets := fstest.MapFS{
		"templates/common/AGENTS.md.tmpl":            {Data: []byte("Project {{.ProjectName}}\n")},
		"templates/common/gitignore.base":            {Data: []byte(".DS_Store\n")},
		"templates/gitignore/Node.gitignore":         {Data: []byte("node_modules/\n")},
		"templates/golden/vite-ts/package.json.tmpl": {Data: []byte("{\"name\": \"{{.NpmPackage}}\"}\n")},
		"templates/golden/vite-ts/.forge-overlay/src/api/client.ts.tmpl": {
			Data: []byte("const base = '{{.APIBaseURL}}';\nexport default base;\n"),
		},
		"templates/golden/vite-ts/.forge-overlay/mise.toml": {Data: []byte("[tools]\nnode = \"24\"\n")},
	}

	vars, err := project.ResolveVariables(project.Input{
		ProjectName: "Web App",
		Language:    "typescript",
		ProjectType: "frontend",
		Stack:       "vite-ts",
		APIBaseURL:  "https://api.example.com",
		AuthorName:  "Ada Lovelace",
		AuthorEmail: "ada@example.com",
		Remote:      project.RemoteNone,
	})
	if err != nil {
		t.Fatalf("ResolveVariables() error = %v", err)
	}

	writer := Writer{Assets: assets}
	if err := writer.Write(tempDir, vars); err != nil {
		t.Fatalf("Write() error = %v", err)
	}

	assertFileContains(t, filepath.Join(tempDir, "package.json"), "\"name\": \"web-app\"")
	assertFileContains(t, filepath.Join(tempDir, "src", "api", "client.ts"), "https://api.example.com")
	assertFileContains(t, filepath.Join(tempDir, "mise.toml"), "node = \"24\"")
	assertFileContains(t, filepath.Join(tempDir, ".gitignore"), "# ===== node gitignore =====")
}

func TestRenderPathExpandsTemplateExpressions(t *testing.T) {
	t.Parallel()

	vars := project.Variables{PythonPackage: "my_cool_api"}

	got, err := renderPath("{{.PythonPackage}}/__init__.py", vars)
	if err != nil {
		t.Fatalf("renderPath() error = %v", err)
	}
	if got != "my_cool_api/__init__.py" {
		t.Fatalf("renderPath() = %q, want %q", got, "my_cool_api/__init__.py")
	}
}

func TestRenderPathPassesThroughPlainPaths(t *testing.T) {
	t.Parallel()

	vars := project.Variables{PythonPackage: "my_cool_api"}

	got, err := renderPath("claude/settings.json", vars)
	if err != nil {
		t.Fatalf("renderPath() error = %v", err)
	}
	if got != "claude/settings.json" {
		t.Fatalf("renderPath() = %q, want %q", got, "claude/settings.json")
	}
}

func TestRenderPathRejectsTraversalAttempts(t *testing.T) {
	t.Parallel()

	vars := project.Variables{PythonPackage: ".."}

	_, err := renderPath("{{.PythonPackage}}/main.py", vars)
	if err == nil {
		t.Fatal("renderPath() expected error for traversal, got nil")
	}
}

func TestRenderPathAllowsDoubleDotWithinSegment(t *testing.T) {
	t.Parallel()

	vars := project.Variables{CSharpNamespace: "My..Ns"}

	got, err := renderPath("{{.CSharpNamespace}}/Program.cs", vars)
	if err != nil {
		t.Fatalf("renderPath() unexpected error = %v", err)
	}
	if got != "My..Ns/Program.cs" {
		t.Fatalf("renderPath() = %q, want %q", got, "My..Ns/Program.cs")
	}
}

func TestMapOutputPath(t *testing.T) {
	t.Parallel()

	tests := []struct {
		input string
		want  string
	}{
		{input: "claude", want: ".claude"},
		{input: "claude/settings.json", want: filepath.Join(".claude", "settings.json")},
		{input: "codex", want: ".codex"},
		{input: "codex/hooks.json", want: filepath.Join(".codex", "hooks.json")},
		{input: "opencode", want: ".opencode"},
		{input: "opencode/plugins/foo.js", want: filepath.Join(".opencode", "plugins/foo.js")},
		{input: "forge", want: ".forge"},
		{input: "forge/hooks/secret-scan.sh", want: filepath.Join(".forge", "hooks/secret-scan.sh")},
		{input: "mise", want: filepath.Join(".config", "mise")},
		{input: "mise/conf.d/otel.toml", want: filepath.Join(".config", "mise", "conf.d/otel.toml")},
		{input: "otel", want: ".otel"},
		{input: "otel/compose.yaml", want: filepath.Join(".otel", "compose.yaml")},
		{input: "other/path", want: "other/path"},
	}

	for _, tc := range tests {
		tc := tc
		t.Run(tc.input, func(t *testing.T) {
			t.Parallel()
			got := mapOutputPath(tc.input)
			if got != tc.want {
				t.Fatalf("mapOutputPath(%q) = %q, want %q", tc.input, got, tc.want)
			}
		})
	}
}

// An agent add-on is a template root of its own, composed after the stack
// overlay: the shared tree, then the stack-specific wiring. Without the
// option none of it is written.
func TestWriterComposesAgentAddonOnlyWhenRequested(t *testing.T) {
	t.Parallel()

	assets := fstest.MapFS{
		"templates/common/AGENTS.md.tmpl":                    {Data: []byte("Project {{.ProjectName}}\n")},
		"templates/common/gitignore.base":                    {Data: []byte(".DS_Store\n")},
		"templates/gitignore/Go.gitignore":                   {Data: []byte("bin/\n")},
		"templates/golden/go-api-chi/go.mod.tmpl":            {Data: []byte("module {{.ModulePath}}\n")},
		"templates/golden/go-api-chi/.forge-overlay/NOTE.md": {Data: []byte("overlay\n")},
		"templates/golden/go-api-chi/.forge-overlay/router.go.tmpl": {
			Data: []byte("package httpapi\n{{- if .Agent }}\n// agent: {{.Agent}}\n{{- end }}\n"),
		},
		"templates/addons/pi/common/Dockerfile.agent":            {Data: []byte("FROM scratch\n")},
		"templates/addons/pi/common/NOTE.md":                     {Data: []byte("addon\n")},
		"templates/addons/pi/common/mise/conf.d/pi.toml":         {Data: []byte("[tasks]\n")},
		"templates/addons/pi/go-api-chi/agent.go.tmpl":           {Data: []byte("// {{.ModulePath}}/internal/piagent\n")},
		"templates/addons/pi/go-cli-cobra/cmd/agent.go.tmpl":     {Data: []byte("package cmd\n")},
		"templates/addons/other/common/SHOULD_NOT_BE_WRITTEN.md": {Data: []byte("other\n")},
	}
	write := func(t *testing.T, agent string) string {
		t.Helper()

		vars, err := project.ResolveVariables(project.Input{
			ProjectName: "Agent App",
			Language:    "go",
			ProjectType: "api",
			Stack:       "go-api-chi",
			Agent:       agent,
			AuthorName:  "Ada Lovelace",
			AuthorEmail: "ada@example.com",
			Remote:      project.RemoteNone,
			ModulePath:  "example.com/agent-app",
		})
		if err != nil {
			t.Fatalf("ResolveVariables() error = %v", err)
		}
		dir := t.TempDir()
		if err := (Writer{Assets: assets}).Write(dir, vars); err != nil {
			t.Fatalf("Write() error = %v", err)
		}
		return dir
	}

	addonPaths := []string{"Dockerfile.agent", ".config/mise/conf.d/pi.toml", "agent.go"}

	t.Run("requested", func(t *testing.T) {
		t.Parallel()

		dir := write(t, "pi")
		for _, path := range addonPaths {
			if _, err := os.Stat(filepath.Join(dir, path)); err != nil {
				t.Fatalf("add-on file %s missing: %v", path, err)
			}
		}
		assertFileContains(t, filepath.Join(dir, "agent.go"), "example.com/agent-app/internal/piagent")
		assertFileContains(t, filepath.Join(dir, "router.go"), "// agent: pi")
		// The add-on is composed last, so it wins over the overlay.
		assertFileContains(t, filepath.Join(dir, "NOTE.md"), "addon")
		for _, path := range []string{"cmd/agent.go", "SHOULD_NOT_BE_WRITTEN.md"} {
			if _, err := os.Stat(filepath.Join(dir, path)); !os.IsNotExist(err) {
				t.Fatalf("%s belongs to another stack or add-on and must not be written (err = %v)", path, err)
			}
		}
	})

	for _, agent := range []string{"", "none"} {
		t.Run("not requested "+agent, func(t *testing.T) {
			t.Parallel()

			dir := write(t, agent)
			for _, path := range addonPaths {
				if _, err := os.Stat(filepath.Join(dir, path)); !os.IsNotExist(err) {
					t.Fatalf("add-on file %s written without --agent (err = %v)", path, err)
				}
			}
			assertFileContains(t, filepath.Join(dir, "NOTE.md"), "overlay")
			data, err := os.ReadFile(filepath.Join(dir, "router.go"))
			if err != nil {
				t.Fatal(err)
			}
			if string(data) != "package httpapi\n" {
				t.Fatalf("router.go = %q, want no agent wiring", data)
			}
		})
	}
}

func TestWriterSvelteKitGitignoreSecretScanAndNoOpencodeJsonc(t *testing.T) {
	t.Parallel()

	tempDir := t.TempDir()
	vars, err := project.ResolveVariables(project.Input{
		ProjectName: "Verify SvelteKit",
		Language:    "typescript",
		ProjectType: "frontend",
		Stack:       "sveltekit",
		APIBaseURL:  "http://localhost:8080",
		AuthorName:  "CI Bot",
		AuthorEmail: "ci@example.com",
		Remote:      project.RemoteNone,
	})
	if err != nil {
		t.Fatalf("ResolveVariables() error = %v", err)
	}

	writer := Writer{Assets: forge.Assets()}
	if err := writer.Write(tempDir, vars); err != nil {
		t.Fatalf("Write() error = %v", err)
	}

	gitignorePath := filepath.Join(tempDir, ".gitignore")
	for _, want := range []string{
		".agents/",
		".claude/",
		".codex/",
		".cursor/",
		".opencode/",
		".DS_Store",
		"._*",
		".Spotlight-V100",
		".Trashes",
	} {
		assertFileContains(t, gitignorePath, want)
	}

	if _, err := os.Stat(filepath.Join(tempDir, "opencode.jsonc")); !os.IsNotExist(err) {
		t.Fatalf("opencode.jsonc must not be created (stat err = %v)", err)
	}

	info, err := os.Stat(filepath.Join(tempDir, ".forge", "hooks", "secret-scan.sh"))
	if err != nil {
		t.Fatalf("Stat(.forge/hooks/secret-scan.sh) error = %v", err)
	}
	if info.Mode().Perm() != 0o755 {
		t.Fatalf(".forge/hooks/secret-scan.sh mode = %#o, want %#o", info.Mode().Perm(), fs.FileMode(0o755))
	}

	if _, err := os.Stat(filepath.Join(tempDir, ".claude", "hooks", "secret-scan.sh")); !os.IsNotExist(err) {
		t.Fatalf(".claude/hooks/secret-scan.sh must not exist (stat err = %v)", err)
	}
}
