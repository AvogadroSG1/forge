package initcmd

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"testing/fstest"

	"forge"
	"forge/internal/delegate"
	"forge/internal/project"
	"forge/internal/remote"
	"forge/internal/scaffold"
	"forge/internal/upgrade"
)

func TestInitializerRunsPhaseOneThenDelegatesThenRemote(t *testing.T) {
	t.Parallel()

	tempDir := t.TempDir()
	runner := &recordingRunner{}
	writer := scaffold.Writer{Assets: fstest.MapFS{
		"templates/common/AGENTS.md.tmpl": {Data: []byte("Project {{.ProjectName}}\n")},
		"templates/common/gitignore.base": {Data: []byte(".DS_Store\n")},
		"templates/seed/skills.json.tmpl": {
			Data: []byte("{\"skills\":[\"golang-cli\",\"mise\"],\"plugins\":[\"peters-bdd-orchestrator\"]}\n"),
		},
		"templates/common/forge/hooks/secret-scan.sh": {Data: []byte("#!/usr/bin/env bash\n")},
		"templates/common/codex/hooks.json":           {Data: []byte("{\"hooks\":{}}\n")},
		"templates/gitignore/Go.gitignore":            {Data: []byte("bin/\n")},
		"templates/golden/go-cli-cobra/main.go.tmpl":  {Data: []byte("package main\n")},
	}}
	init := Initializer{Writer: writer, Runner: runner}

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

	if err := init.Run(context.Background(), tempDir, vars); err != nil {
		t.Fatalf("Run() error = %v", err)
	}

	want := []string{
		"git init",
		"git identity name",
		"git identity email",
		"bd init",
		"instill bootstrap",
		"instill init",
		"instill pick plugin",
		"instill sync",
		"mise trust",
		"mise install",
		"go mod tidy",
		"lefthook install",
		"fitness functions onboard",
		"git add",
		"git commit",
	}
	if got := runner.stepNames(); !equalStrings(got, want) {
		t.Fatalf("step order = %#v, want %#v", got, want)
	}

	assertRecordedStepArgs(t, runner.steps, "instill init", "init", "--force", "--skills", "golang-cli,mise", "--targets", "agent-skills,codex")
	assertRecordedStepArgs(t, runner.steps, "mise trust", "trust", "--all")
}

func TestInitializerStampsForgeManifest(t *testing.T) {
	t.Parallel()

	tempDir := t.TempDir()
	runner := &recordingRunner{}
	writer := scaffold.Writer{Assets: fstest.MapFS{
		"templates/common/AGENTS.md.tmpl": {Data: []byte("Project {{.ProjectName}}\n")},
		"templates/common/gitignore.base": {Data: []byte(".DS_Store\n")},
		"templates/seed/skills.json.tmpl": {
			Data: []byte("{\"skills\":[\"golang-cli\",\"mise\"]}\n"),
		},
		"templates/common/forge/hooks/secret-scan.sh": {Data: []byte("#!/usr/bin/env bash\n")},
		"templates/common/codex/hooks.json":           {Data: []byte("{\"hooks\":{}}\n")},
		"templates/gitignore/Go.gitignore":            {Data: []byte("bin/\n")},
		"templates/golden/go-cli-cobra/main.go.tmpl":  {Data: []byte("package main\n")},
	}}
	init := Initializer{Writer: writer, Runner: runner}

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

	if err := init.Run(context.Background(), tempDir, vars); err != nil {
		t.Fatalf("Run() error = %v", err)
	}

	// The manifest and legacy marker are stamped during Phase 1, before the
	// remote publish step's git add/commit, so both ride the scaffold commit.
	m, err := upgrade.ReadManifest(tempDir)
	if err != nil {
		t.Fatalf("ReadManifest() error = %v; init must stamp .forge/manifest.json", err)
	}
	if m.InfraVersion != upgrade.Version {
		t.Fatalf("manifest infraVersion = %d, want %d", m.InfraVersion, upgrade.Version)
	}
	if m.Language != "go" || m.Stack != "go-cli-cobra" {
		t.Fatalf("manifest params = %+v, want language go / stack go-cli-cobra", m)
	}

	legacy, err := os.ReadFile(filepath.Join(tempDir, ".forge-infra-version"))
	if err != nil {
		t.Fatalf("legacy marker not written: %v", err)
	}
	if strings.TrimSpace(string(legacy)) != strconv.Itoa(upgrade.Version) {
		t.Fatalf("legacy marker = %q, want %d", string(legacy), upgrade.Version)
	}
}

func TestInitializerRunsUvSyncForPythonProjects(t *testing.T) {
	t.Parallel()

	tempDir := t.TempDir()
	runner := &recordingRunner{}
	writer := scaffold.Writer{Assets: fstest.MapFS{
		"templates/common/AGENTS.md.tmpl": {Data: []byte("Project {{.ProjectName}}\n")},
		"templates/common/gitignore.base": {Data: []byte(".DS_Store\n")},
		"templates/seed/skills.json.tmpl": {
			Data: []byte("{\"skills\":[\"mise\"],\"plugins\":[\"peters-bdd-orchestrator\"]}\n"),
		},
		"templates/common/forge/hooks/secret-scan.sh":           {Data: []byte("#!/usr/bin/env bash\n")},
		"templates/common/codex/hooks.json":                     {Data: []byte("{\"hooks\":{}}\n")},
		"templates/gitignore/Python.gitignore":                  {Data: []byte("__pycache__/\n")},
		"templates/golden/python-cli-typer/pyproject.toml.tmpl": {Data: []byte("[project]\nname = \"app\"\n")},
	}}
	init := Initializer{Writer: writer, Runner: runner}

	vars, err := project.ResolveVariables(project.Input{
		ProjectName: "Snake App",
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

	if err := init.Run(context.Background(), tempDir, vars); err != nil {
		t.Fatalf("Run() error = %v", err)
	}

	want := []string{
		"git init",
		"git identity name",
		"git identity email",
		"bd init",
		"instill bootstrap",
		"instill init",
		"instill pick plugin",
		"instill sync",
		"mise trust",
		"mise install",
		"uv sync",
		"lefthook install",
		"fitness functions onboard",
		"git add",
		"git commit",
	}
	if got := runner.stepNames(); !equalStrings(got, want) {
		t.Fatalf("step order = %#v, want %#v", got, want)
	}

	assertRecordedStepArgs(t, runner.steps, "uv sync", "exec", "--", "uv", "sync")
}

func TestInitializerPassesSeedSkillsToInstillInit(t *testing.T) {
	t.Parallel()

	tempDir := t.TempDir()
	runner := &recordingRunner{}
	writer := scaffold.Writer{Assets: fstest.MapFS{
		"templates/common/AGENTS.md.tmpl": {Data: []byte("Project {{.ProjectName}}\n")},
		"templates/common/gitignore.base": {Data: []byte(".DS_Store\n")},
		"templates/seed/skills.json.tmpl": {
			Data: []byte("{\"skills\":[\"golang-cli\",\"mise\",\"brainstorming\"]}\n"),
		},
		"templates/common/forge/hooks/secret-scan.sh": {Data: []byte("#!/usr/bin/env bash\n")},
		"templates/common/codex/hooks.json":           {Data: []byte("{\"hooks\":{}}\n")},
		"templates/gitignore/Go.gitignore":            {Data: []byte("bin/\n")},
		"templates/golden/go-cli-cobra/main.go.tmpl":  {Data: []byte("package main\n")},
	}}
	init := Initializer{Writer: writer, Runner: runner}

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

	if err := init.Run(context.Background(), tempDir, vars); err != nil {
		t.Fatalf("Run() error = %v", err)
	}

	assertRecordedStepArgs(t, runner.steps, "instill init",
		"init", "--force", "--skills", "golang-cli,mise,brainstorming", "--targets", "agent-skills,codex")
}

func TestInitializerFallsBackToPerSkillInstillInitWhenCombinedInitFails(t *testing.T) {
	t.Parallel()

	tempDir := t.TempDir()
	runner := &recordingRunner{
		failRun: func(step string, command string, args []string) error {
			if command != "instill" || len(args) == 0 || args[0] != "init" {
				return nil
			}

			switch {
			case step == "instill init":
				return errors.New("combined init failed")
			case skillArg(args) == "writing-rules":
				return errors.New("permission denied")
			default:
				return nil
			}
		},
	}
	writer := scaffold.Writer{Assets: fstest.MapFS{
		"templates/common/AGENTS.md.tmpl": {Data: []byte("Project {{.ProjectName}}\n")},
		"templates/common/gitignore.base": {Data: []byte(".DS_Store\n")},
		"templates/seed/skills.json.tmpl": {
			Data: []byte("{\"skills\":[\"golang-cli\",\"writing-rules\",\"mise\"]}\n"),
		},
		"templates/common/forge/hooks/secret-scan.sh": {Data: []byte("#!/usr/bin/env bash\n")},
		"templates/common/codex/hooks.json":           {Data: []byte("{\"hooks\":{}}\n")},
		"templates/gitignore/Go.gitignore":            {Data: []byte("bin/\n")},
		"templates/golden/go-cli-cobra/main.go.tmpl":  {Data: []byte("package main\n")},
	}}
	init := Initializer{Writer: writer, Runner: runner}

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

	if err := init.Run(context.Background(), tempDir, vars); err != nil {
		t.Fatalf("Run() error = %v", err)
	}

	assertRecordedStepArgs(t, runner.steps, "instill init",
		"init", "--force", "--skills", "golang-cli,writing-rules,mise", "--targets", "agent-skills,codex")
	assertRecordedStepArgs(t, runner.steps, "instill init (golang-cli)",
		"init", "--force", "--skills", "golang-cli", "--targets", "agent-skills,codex")
	assertRecordedStepArgs(t, runner.steps, "instill init (writing-rules)",
		"init", "--force", "--skills", "writing-rules", "--targets", "agent-skills,codex")
	assertRecordedStepArgs(t, runner.steps, "instill init (mise)",
		"init", "--force", "--skills", "mise", "--targets", "agent-skills,codex")
	assertRecordedStepArgs(t, runner.steps, "instill init (retry)",
		"init", "--force", "--skills", "golang-cli,mise", "--targets", "agent-skills,codex")

	if !hasStep(runner.steps, "instill sync") {
		t.Fatalf("instill sync should run after successful fallback init: %#v", runner.stepNames())
	}
}

func TestInitializerContinuesWhenNoSeedSkillsCanBeInitialized(t *testing.T) {
	t.Parallel()

	tempDir := t.TempDir()
	runner := &recordingRunner{
		failRun: func(_ string, command string, args []string) error {
			if command != "instill" || len(args) == 0 || args[0] != "init" {
				return nil
			}
			return errors.New("permission denied")
		},
	}
	writer := scaffold.Writer{Assets: fstest.MapFS{
		"templates/common/AGENTS.md.tmpl": {Data: []byte("Project {{.ProjectName}}\n")},
		"templates/common/gitignore.base": {Data: []byte(".DS_Store\n")},
		"templates/seed/skills.json.tmpl": {
			Data: []byte("{\"skills\":[\"executing-plans\",\"mise\"]}\n"),
		},
		"templates/common/forge/hooks/secret-scan.sh": {Data: []byte("#!/usr/bin/env bash\n")},
		"templates/common/codex/hooks.json":           {Data: []byte("{\"hooks\":{}}\n")},
		"templates/gitignore/Go.gitignore":            {Data: []byte("bin/\n")},
		"templates/golden/go-cli-cobra/main.go.tmpl":  {Data: []byte("package main\n")},
	}}
	init := Initializer{Writer: writer, Runner: runner}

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

	if err := init.Run(context.Background(), tempDir, vars); err != nil {
		t.Fatalf("Run() error = %v", err)
	}

	if hasStep(runner.steps, "instill sync") {
		t.Fatalf("instill sync should be skipped when no skills can be initialized: %#v", runner.stepNames())
	}
}

func TestInitializerSkipsSkillSetupWhenInstillBootstrapFails(t *testing.T) {
	t.Parallel()

	tempDir := t.TempDir()
	runner := &recordingRunner{
		failRun: func(step string, _ string, _ []string) error {
			if step == "instill bootstrap" {
				return errors.New("brew not found")
			}
			return nil
		},
	}
	writer := scaffold.Writer{Assets: fstest.MapFS{
		"templates/common/AGENTS.md.tmpl": {Data: []byte("Project {{.ProjectName}}\n")},
		"templates/common/gitignore.base": {Data: []byte(".DS_Store\n")},
		"templates/seed/skills.json.tmpl": {
			Data: []byte("{\"skills\":[\"mise\"]}\n"),
		},
		"templates/common/forge/hooks/secret-scan.sh": {Data: []byte("#!/usr/bin/env bash\n")},
		"templates/common/codex/hooks.json":           {Data: []byte("{\"hooks\":{}}\n")},
		"templates/gitignore/Go.gitignore":            {Data: []byte("bin/\n")},
		"templates/golden/go-cli-cobra/main.go.tmpl":  {Data: []byte("package main\n")},
	}}
	init := Initializer{Writer: writer, Runner: runner}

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

	if err := init.Run(context.Background(), tempDir, vars); err != nil {
		t.Fatalf("Run() error = %v", err)
	}

	for _, step := range []string{"instill init", "instill sync"} {
		if hasStep(runner.steps, step) {
			t.Fatalf("%s should be skipped when instill bootstrap fails: %#v", step, runner.stepNames())
		}
	}
	if !hasStep(runner.steps, "git commit") {
		t.Fatalf("init should continue past a failed instill bootstrap: %#v", runner.stepNames())
	}
}

func TestInitializeInstillPlugin(t *testing.T) {
	t.Parallel()

	tempDir := t.TempDir()
	runner := &recordingRunner{}
	writer := scaffold.Writer{Assets: fstest.MapFS{
		"templates/common/AGENTS.md.tmpl": {Data: []byte("Project {{.ProjectName}}\n")},
		"templates/common/gitignore.base": {Data: []byte(".DS_Store\n")},
		"templates/seed/skills.json.tmpl": {
			Data: []byte("{\"skills\":[\"golang-cli\",\"mise\"],\"plugins\":[\"peters-bdd-orchestrator\"]}\n"),
		},
		"templates/common/forge/hooks/secret-scan.sh": {Data: []byte("#!/usr/bin/env bash\n")},
		"templates/common/codex/hooks.json":           {Data: []byte("{\"hooks\":{}}\n")},
		"templates/gitignore/Go.gitignore":            {Data: []byte("bin/\n")},
		"templates/golden/go-cli-cobra/main.go.tmpl":  {Data: []byte("package main\n")},
	}}
	init := Initializer{Writer: writer, Runner: runner}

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

	if err := init.Run(context.Background(), tempDir, vars); err != nil {
		t.Fatalf("Run() error = %v", err)
	}

	assertRecordedStepArgs(t, runner.steps, "instill pick plugin", "pick", "--type", "plugin", "peters-bdd-orchestrator")

	var pluginStep *recordedStep
	for i := range runner.steps {
		if runner.steps[i].name == "instill pick plugin" {
			pluginStep = &runner.steps[i]
			break
		}
	}
	if pluginStep != nil && pluginStep.command != "instill" {
		t.Errorf("step \"instill pick plugin\" command = %q, want \"instill\"", pluginStep.command)
	}

	initIdx := slices.Index(runner.stepNames(), "instill init")
	pluginIdx := slices.Index(runner.stepNames(), "instill pick plugin")
	syncIdx := slices.Index(runner.stepNames(), "instill sync")

	if initIdx == -1 {
		t.Fatalf("step \"instill init\" not found in recorded steps: %#v", runner.stepNames())
	}
	if syncIdx == -1 {
		t.Fatalf("step \"instill sync\" not found in recorded steps: %#v", runner.stepNames())
	}
	if !(initIdx < pluginIdx && pluginIdx < syncIdx) {
		t.Fatalf("expected step order instill init < instill pick plugin < instill sync, got initIdx=%d, pluginIdx=%d, syncIdx=%d",
			initIdx, pluginIdx, syncIdx)
	}
}

func TestInitializerFallsBackToPerPluginPickWhenCombinedPickFails(t *testing.T) {
	t.Parallel()

	tempDir := t.TempDir()
	runner := &recordingRunner{
		failRun: func(step string, command string, args []string) error {
			if command != "instill" || len(args) == 0 || args[0] != "pick" {
				return nil
			}
			switch {
			case step == "instill pick plugin":
				return errors.New("combined pick failed")
			case lastArg(args) == "broken/plugin":
				return errors.New("plugin not found")
			default:
				return nil
			}
		},
	}
	writer := scaffold.Writer{Assets: fstest.MapFS{
		"templates/common/AGENTS.md.tmpl": {Data: []byte("Project {{.ProjectName}}\n")},
		"templates/common/gitignore.base": {Data: []byte(".DS_Store\n")},
		"templates/seed/skills.json.tmpl": {
			Data: []byte("{\"skills\":[\"ai-workflow/herdr\"],\"plugins\":[\"go-skills\",\"broken/plugin\",\"peters-bdd-orchestrator\"]}\n"),
		},
		"templates/common/forge/hooks/secret-scan.sh": {Data: []byte("#!/usr/bin/env bash\n")},
		"templates/common/codex/hooks.json":           {Data: []byte("{\"hooks\":{}}\n")},
		"templates/gitignore/Go.gitignore":            {Data: []byte("bin/\n")},
		"templates/golden/go-cli-cobra/main.go.tmpl":  {Data: []byte("package main\n")},
	}}
	init := Initializer{Writer: writer, Runner: runner}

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

	if err := init.Run(context.Background(), tempDir, vars); err != nil {
		t.Fatalf("Run() error = %v", err)
	}

	assertRecordedStepArgs(t, runner.steps, "instill pick plugin",
		"pick", "--type", "plugin", "go-skills", "broken/plugin", "peters-bdd-orchestrator")
	assertRecordedStepArgs(t, runner.steps, "instill pick plugin (go-skills)",
		"pick", "--type", "plugin", "go-skills")
	assertRecordedStepArgs(t, runner.steps, "instill pick plugin (broken/plugin)",
		"pick", "--type", "plugin", "broken/plugin")
	assertRecordedStepArgs(t, runner.steps, "instill pick plugin (peters-bdd-orchestrator)",
		"pick", "--type", "plugin", "peters-bdd-orchestrator")

	if !hasStep(runner.steps, "instill sync") {
		t.Fatalf("instill sync should run after successful fallback plugin pick: %#v", runner.stepNames())
	}
}

func TestReadSeedManifest(t *testing.T) {
	t.Parallel()

	universalSkillsWant := []string{
		"DevOps/github/git-pushing",
		"ai-workflow/plannotator-compound",
		"ai-workflow/plannotator-setup-goal",
		"ai-workflow/plannotator-visual-explainer",
		"productivity/mermaid/mermaid-architecture-review",
		"productivity/mermaid/mermaid-base",
		"productivity/mermaid/mermaid-diagram-builder",
		"productivity/mermaid/mermaid-preview-refinement",
		"productivity/mermaid/mermaid-publishing",
	}
	universalPluginsWant := []string{
		"mattpocock/mattpocock-skills",
		"obsidian-skills/obsidian",
	}

	languages := []string{"go", "python", "csharp", "typescript"}

	t.Run("UniversalSkillsAndPluginsPresent", func(t *testing.T) {
		for _, lang := range languages {
			manifest, err := readSeedManifest(forge.Assets(), lang)
			if err != nil {
				t.Fatalf("readSeedManifest(%s) error = %v", lang, err)
			}
			for _, want := range universalSkillsWant {
				if !slices.Contains(manifest.Skills, want) {
					t.Errorf("readSeedManifest(%s) missing universal skill %q", lang, want)
				}
			}
			for _, want := range universalPluginsWant {
				if !slices.Contains(manifest.Plugins, want) {
					t.Errorf("readSeedManifest(%s) missing universal plugin %q", lang, want)
				}
			}
		}
	})

	t.Run("ObsoleteSkillsAbsent", func(t *testing.T) {
		obsoletePrefixes := []string{
			"superpowers/",
			"ai-workflow/mattpocock/",
			"ai-workflow/mpocock/",
			"ai-workflow/hookify/",
			"coding/golang/",
			"coding/python/",
			"coding/dotnet/",
			"Devops/git/",
			"productivity/obsidian/",
		}
		for _, lang := range languages {
			manifest, err := readSeedManifest(forge.Assets(), lang)
			if err != nil {
				t.Fatalf("readSeedManifest(%s) error = %v", lang, err)
			}
			for _, skill := range manifest.Skills {
				for _, prefix := range obsoletePrefixes {
					if strings.HasPrefix(skill, prefix) {
						t.Errorf("readSeedManifest(%s) contains obsolete skill %q (prefix %q)", lang, skill, prefix)
					}
				}
				if skill == "productivity/mermaid" {
					t.Errorf("readSeedManifest(%s) contains obsolete bare skill %q", lang, skill)
				}
			}
		}
	})

	t.Run("LanguageSlicesRetained", func(t *testing.T) {
		type langTest struct {
			lang              string
			wantSkills        []string
			wantPlugins       []string
			disallowedPlugins []string
			wantAPM           []string
			disallowedAPM     []string
		}

		tests := []langTest{
			{
				lang:              "go",
				wantAPM:           []string{"AvogadroSG1/go-skills"},
				disallowedAPM:     []string{"AvogadroSG1/python-skills", "AvogadroSG1/dotnet-skills", "AvogadroSG1/databricks-skills"},
				disallowedPlugins: []string{"go-skills", "python-skills", "dotnet-skills", "peters-bdd-orchestrator", "claude-code-workflows/javascript-typescript"},
			},
			{
				lang:              "python",
				wantAPM:           []string{"AvogadroSG1/python-skills"},
				disallowedAPM:     []string{"AvogadroSG1/go-skills", "AvogadroSG1/dotnet-skills", "AvogadroSG1/databricks-skills"},
				disallowedPlugins: []string{"go-skills", "python-skills", "dotnet-skills", "peters-bdd-orchestrator", "claude-code-workflows/javascript-typescript"},
			},
			{
				lang:              "csharp",
				wantAPM:           []string{"AvogadroSG1/dotnet-skills"},
				disallowedAPM:     []string{"AvogadroSG1/go-skills", "AvogadroSG1/python-skills", "AvogadroSG1/databricks-skills"},
				disallowedPlugins: []string{"go-skills", "python-skills", "dotnet-skills", "peters-bdd-orchestrator", "claude-code-workflows/javascript-typescript"},
			},
			{
				lang:       "typescript",
				wantSkills: []string{"coding/front-end/frontend-design"},
				wantPlugins: []string{
					"addy-web-quality-skills/web-quality-skills",
					"claude-code-workflows/javascript-typescript",
					"claude-code-workflows/ui-design",
				},
				disallowedPlugins: []string{"go-skills", "python-skills", "dotnet-skills", "peters-bdd-orchestrator"},
				disallowedAPM:     []string{"AvogadroSG1/go-skills", "AvogadroSG1/python-skills", "AvogadroSG1/dotnet-skills"},
			},
		}

		for _, tc := range tests {
			manifest, err := readSeedManifest(forge.Assets(), tc.lang)
			if err != nil {
				t.Fatalf("readSeedManifest(%s) error = %v", tc.lang, err)
			}
			for _, want := range tc.wantSkills {
				if !slices.Contains(manifest.Skills, want) {
					t.Errorf("readSeedManifest(%s) missing language skill %q", tc.lang, want)
				}
			}
			for _, want := range tc.wantPlugins {
				if !slices.Contains(manifest.Plugins, want) {
					t.Errorf("readSeedManifest(%s) missing language plugin %q", tc.lang, want)
				}
			}
			for _, disallowed := range tc.disallowedPlugins {
				if slices.Contains(manifest.Plugins, disallowed) {
					t.Errorf("readSeedManifest(%s) contains disallowed plugin %q", tc.lang, disallowed)
				}
			}
			if !slices.Equal(manifest.APM, tc.wantAPM) {
				t.Errorf("readSeedManifest(%s) APM = %v, want %v", tc.lang, manifest.APM, tc.wantAPM)
			}
			for _, disallowed := range tc.disallowedAPM {
				if slices.Contains(manifest.APM, disallowed) {
					t.Errorf("readSeedManifest(%s) contains disallowed APM dependency %q", tc.lang, disallowed)
				}
			}
		}
	})
}

func TestInitializerStopsAtTheFailedStepWithRecoveryText(t *testing.T) {
	t.Parallel()

	tempDir := t.TempDir()
	runner := &recordingRunner{failStep: "instill init"}
	writer := scaffold.Writer{Assets: fstest.MapFS{
		"templates/common/AGENTS.md.tmpl":             {Data: []byte("Project {{.ProjectName}}\n")},
		"templates/common/gitignore.base":             {Data: []byte(".DS_Store\n")},
		"templates/seed/skills.json.tmpl":             {Data: []byte("{\"skills\":[\"mise\"]}\n")},
		"templates/common/forge/hooks/secret-scan.sh": {Data: []byte("#!/usr/bin/env bash\n")},
		"templates/common/codex/hooks.json":           {Data: []byte("{\"hooks\":{}}\n")},
		"templates/gitignore/Go.gitignore":            {Data: []byte("bin/\n")},
		"templates/golden/go-cli-cobra/main.go":       {Data: []byte("package main\n")},
	}}
	init := Initializer{Writer: writer, Runner: runner}

	err := init.Run(context.Background(), tempDir, project.Variables{
		ProjectName: "Sample App",
		Language:    "go",
		Stack:       "go-cli-cobra",
		AuthorName:  "Ada Lovelace",
		AuthorEmail: "ada@example.com",
		Remote:      project.RemoteNone,
	})
	if err == nil {
		t.Fatal("Run() error = nil, want error")
	}
	if !strings.Contains(err.Error(), `init failed at step "instill init"`) {
		t.Fatalf("Run() error = %v, want failed step text", err)
	}
	if !strings.Contains(err.Error(), "delete the directory recursively") {
		t.Fatalf("Run() error = %v, want recovery text", err)
	}
}

// ADR-0024: Lefthook is the sole owner of .git/hooks and Beads runs as a
// Lefthook command, so bd must not install its own hooks (--skip-hooks) and
// `lefthook install` must not need --force to take over core.hooksPath.
func TestInitializerLetsLefthookOwnGitHooks(t *testing.T) {
	t.Parallel()

	tempDir := t.TempDir()
	runner := &recordingRunner{}
	writer := scaffold.Writer{Assets: fstest.MapFS{
		"templates/common/AGENTS.md.tmpl":             {Data: []byte("Project {{.ProjectName}}\n")},
		"templates/common/gitignore.base":             {Data: []byte(".DS_Store\n")},
		"templates/seed/skills.json.tmpl":             {Data: []byte("{\"skills\":[\"mise\"]}\n")},
		"templates/common/forge/hooks/secret-scan.sh": {Data: []byte("#!/usr/bin/env bash\n")},
		"templates/common/codex/hooks.json":           {Data: []byte("{\"hooks\":{}}\n")},
		"templates/gitignore/Go.gitignore":            {Data: []byte("bin/\n")},
		"templates/golden/go-cli-cobra/main.go":       {Data: []byte("package main\n")},
	}}
	init := Initializer{Writer: writer, Runner: runner}

	err := init.Run(context.Background(), tempDir, project.Variables{
		ProjectName: "Sample App",
		Language:    "go",
		Stack:       "go-cli-cobra",
		AuthorName:  "Ada Lovelace",
		AuthorEmail: "ada@example.com",
		Remote:      project.RemoteNone,
	})
	if err != nil {
		t.Fatalf("Run() error = %v", err)
	}

	assertRecordedStepArgs(t, runner.steps, "bd init", "init", "--skip-hooks")
	assertRecordedStepArgs(t, runner.steps, "lefthook install", "exec", "--", "lefthook", "install")
	if slices.Contains(runner.stepNames(), "lefthook chain repair") {
		t.Fatal("init still runs the Beads/Lefthook chain repair; ADR-0024 removed it")
	}
}

func TestInitializerSecuresBeadsDirPermissions(t *testing.T) {
	t.Parallel()

	tempDir := t.TempDir()
	runner := &recordingRunner{
		afterStep: func(dir string, step string, _ string, _ ...string) error {
			if step == "bd init" {
				// bd init creates .beads under the ambient umask → 0755.
				if err := os.MkdirAll(filepath.Join(dir, ".beads"), 0o755); err != nil {
					return err
				}
				return os.Chmod(filepath.Join(dir, ".beads"), 0o755)
			}
			return nil
		},
	}
	writer := scaffold.Writer{Assets: fstest.MapFS{
		"templates/common/AGENTS.md.tmpl":             {Data: []byte("Project {{.ProjectName}}\n")},
		"templates/common/gitignore.base":             {Data: []byte(".DS_Store\n")},
		"templates/seed/skills.json.tmpl":             {Data: []byte("{\"skills\":[\"mise\"]}\n")},
		"templates/common/forge/hooks/secret-scan.sh": {Data: []byte("#!/usr/bin/env bash\n")},
		"templates/common/codex/hooks.json":           {Data: []byte("{\"hooks\":{}}\n")},
		"templates/gitignore/Go.gitignore":            {Data: []byte("bin/\n")},
		"templates/golden/go-cli-cobra/main.go":       {Data: []byte("package main\n")},
	}}
	init := Initializer{Writer: writer, Runner: runner}

	err := init.Run(context.Background(), tempDir, project.Variables{
		ProjectName: "Sample App",
		Language:    "go",
		Stack:       "go-cli-cobra",
		AuthorName:  "Ada Lovelace",
		AuthorEmail: "ada@example.com",
		Remote:      project.RemoteNone,
	})
	if err != nil {
		t.Fatalf("Run() error = %v", err)
	}

	info, err := os.Stat(filepath.Join(tempDir, ".beads"))
	if err != nil {
		t.Fatalf("Stat(.beads) error = %v", err)
	}
	if info.Mode().Perm() != 0o700 {
		t.Fatalf(".beads mode after init = %o, want 700 (bd requires owner-only)", info.Mode().Perm())
	}
}

func assertRecordedStepArgs(t *testing.T, steps []recordedStep, name string, wantArgs ...string) {
	t.Helper()

	for _, step := range steps {
		if step.name != name {
			continue
		}
		if !equalStrings(step.args, wantArgs) {
			t.Fatalf("%s args = %#v, want %#v", name, step.args, wantArgs)
		}
		return
	}

	t.Fatalf("%s step not recorded", name)
}

type recordingRunner struct {
	failStep  string
	steps     []recordedStep
	afterStep func(dir string, step string, command string, args ...string) error
	failRun   func(step string, command string, args []string) error
}

type recordedStep struct {
	name    string
	command string
	args    []string
}

func (r *recordingRunner) Run(_ context.Context, dir string, step string, command string, args ...string) error {
	r.steps = append(r.steps, recordedStep{name: step, command: command, args: args})
	if r.failRun != nil {
		if err := r.failRun(step, command, args); err != nil {
			return err
		}
	}
	if step == r.failStep {
		return errors.New("boom")
	}
	if r.afterStep != nil {
		return r.afterStep(dir, step, command, args...)
	}

	return nil
}

func (r *recordingRunner) stepNames() []string {
	names := make([]string, 0, len(r.steps))
	for _, step := range r.steps {
		names = append(names, step.name)
	}

	return names
}

func equalStrings(left, right []string) bool {
	if len(left) != len(right) {
		return false
	}
	for index := range left {
		if left[index] != right[index] {
			return false
		}
	}

	return true
}

func hasStep(steps []recordedStep, name string) bool {
	for _, step := range steps {
		if step.name == name {
			return true
		}
	}

	return false
}

func lastArg(args []string) string {
	if len(args) == 0 {
		return ""
	}

	return args[len(args)-1]
}

func skillArg(args []string) string {
	for i, arg := range args {
		if arg == "--skills" && i+1 < len(args) {
			return args[i+1]
		}
	}
	return ""
}

func TestInitializerRunsNpmInstallForTypescriptProjects(t *testing.T) {
	t.Parallel()

	tempDir := t.TempDir()
	runner := &recordingRunner{}
	writer := scaffold.Writer{Assets: fstest.MapFS{
		"templates/common/AGENTS.md.tmpl": {Data: []byte("Project {{.ProjectName}}\n")},
		"templates/common/gitignore.base": {Data: []byte(".DS_Store\n")},
		"templates/seed/skills.json.tmpl": {
			Data: []byte("{\"skills\":[\"mise\"],\"plugins\":[\"peters-bdd-orchestrator\"]}\n"),
		},
		"templates/common/forge/hooks/secret-scan.sh": {Data: []byte("#!/usr/bin/env bash\n")},
		"templates/common/codex/hooks.json":           {Data: []byte("{\"hooks\":{}}\n")},
		"templates/gitignore/Node.gitignore":          {Data: []byte("node_modules/\n")},
		"templates/golden/vite-ts/package.json.tmpl":  {Data: []byte("{\"name\": \"{{.NpmPackage}}\"}\n")},
	}}
	init := Initializer{Writer: writer, Runner: runner}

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

	if err := init.Run(context.Background(), tempDir, vars); err != nil {
		t.Fatalf("Run() error = %v", err)
	}

	want := []string{
		"git init",
		"git identity name",
		"git identity email",
		"bd init",
		"instill bootstrap",
		"instill init",
		"instill pick plugin",
		"instill sync",
		"mise trust",
		"mise install",
		"npm install",
		"lefthook install",
		"fitness functions onboard",
		"git add",
		"git commit",
	}
	if got := runner.stepNames(); !equalStrings(got, want) {
		t.Fatalf("step order = %#v, want %#v", got, want)
	}

	assertRecordedStepArgs(t, runner.steps, "npm install", "exec", "--", "npm", "install")
}

func TestInitializerRunsWebNpmInstallForFullstackProjects(t *testing.T) {
	t.Parallel()

	tempDir := t.TempDir()
	runner := &recordingRunner{}
	writer := scaffold.Writer{Assets: fstest.MapFS{
		"templates/common/AGENTS.md.tmpl": {Data: []byte("Project {{.ProjectName}}\n")},
		"templates/common/gitignore.base": {Data: []byte(".DS_Store\n")},
		"templates/seed/skills.json.tmpl": {
			Data: []byte("{\"skills\":[\"mise\"],\"plugins\":[\"peters-bdd-orchestrator\"]}\n"),
		},
		"templates/common/forge/hooks/secret-scan.sh": {Data: []byte("#!/usr/bin/env bash\n")},
		"templates/common/codex/hooks.json":           {Data: []byte("{\"hooks\":{}}\n")},
		"templates/gitignore/Go.gitignore":            {Data: []byte("bin/\n")},
		"templates/gitignore/Node.gitignore":          {Data: []byte("node_modules/\n")},
		"templates/golden/go-api-chi/go.mod.tmpl":     {Data: []byte("module {{.ModulePath}}\n")},
		"templates/golden/vite-ts/package.json.tmpl":  {Data: []byte("{\"name\": \"{{.NpmPackage}}\"}\n")},
	}}
	init := Initializer{Writer: writer, Runner: runner}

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

	if err := init.Run(context.Background(), tempDir, vars); err != nil {
		t.Fatalf("Run() error = %v", err)
	}

	want := []string{
		"git init",
		"git identity name",
		"git identity email",
		"bd init",
		"instill bootstrap",
		"instill init",
		"instill pick plugin",
		"instill sync",
		"mise trust",
		"mise install",
		"go mod tidy",
		"npm install (web)",
		"lefthook install",
		"fitness functions onboard",
		"git add",
		"git commit",
	}
	if got := runner.stepNames(); !equalStrings(got, want) {
		t.Fatalf("step order = %#v, want %#v", got, want)
	}

	assertRecordedStepArgs(t, runner.steps, "npm install (web)", "exec", "--", "npm", "--prefix", "web", "install")
}

func TestCleanupEmptyToolDirs(t *testing.T) {
	t.Parallel()

	t.Run("removes empty tool dirs", func(t *testing.T) {
		t.Parallel()

		tempDir := t.TempDir()
		runner := &recordingRunner{
			afterStep: func(dir string, step string, _ string, _ ...string) error {
				if step == "instill init" {
					if err := os.MkdirAll(filepath.Join(dir, "claude"), 0o755); err != nil {
						return err
					}
					if err := os.MkdirAll(filepath.Join(dir, "codex"), 0o755); err != nil {
						return err
					}
					if err := os.MkdirAll(filepath.Join(dir, "opencode"), 0o755); err != nil {
						return err
					}
				}
				return nil
			},
		}
		writer := scaffold.Writer{Assets: fstest.MapFS{
			"templates/common/AGENTS.md.tmpl":             {Data: []byte("Project {{.ProjectName}}\n")},
			"templates/common/gitignore.base":             {Data: []byte(".DS_Store\n")},
			"templates/seed/skills.json.tmpl":             {Data: []byte("{\"skills\":[\"mise\"]}\n")},
			"templates/common/forge/hooks/secret-scan.sh": {Data: []byte("#!/usr/bin/env bash\n")},
			"templates/common/codex/hooks.json":           {Data: []byte("{\"hooks\":{}}\n")},
			"templates/gitignore/Go.gitignore":            {Data: []byte("bin/\n")},
			"templates/golden/go-cli-cobra/main.go.tmpl":  {Data: []byte("package main\n")},
		}}
		init := Initializer{Writer: writer, Runner: runner}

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

		if err := init.Run(context.Background(), tempDir, vars); err != nil {
			t.Fatalf("Run() error = %v", err)
		}

		for _, toolDir := range []string{"claude", "codex", "opencode"} {
			target := filepath.Join(tempDir, toolDir)
			if _, err := os.Stat(target); !os.IsNotExist(err) {
				t.Errorf("empty tool directory %q was not removed", toolDir)
			}
		}
	})

	t.Run("preserves non-empty tool dirs", func(t *testing.T) {
		t.Parallel()

		tempDir := t.TempDir()
		runner := &recordingRunner{
			afterStep: func(dir string, step string, _ string, _ ...string) error {
				if step == "instill init" {
					if err := os.MkdirAll(filepath.Join(dir, "claude"), 0o755); err != nil {
						return err
					}
					if err := os.MkdirAll(filepath.Join(dir, "codex"), 0o755); err != nil {
						return err
					}
					opencodeDir := filepath.Join(dir, "opencode")
					if err := os.MkdirAll(opencodeDir, 0o755); err != nil {
						return err
					}
					if err := os.WriteFile(filepath.Join(opencodeDir, "plugin.js"), []byte("// custom"), 0o644); err != nil {
						return err
					}
				}
				return nil
			},
		}
		writer := scaffold.Writer{Assets: fstest.MapFS{
			"templates/common/AGENTS.md.tmpl":             {Data: []byte("Project {{.ProjectName}}\n")},
			"templates/common/gitignore.base":             {Data: []byte(".DS_Store\n")},
			"templates/seed/skills.json.tmpl":             {Data: []byte("{\"skills\":[\"mise\"]}\n")},
			"templates/common/forge/hooks/secret-scan.sh": {Data: []byte("#!/usr/bin/env bash\n")},
			"templates/common/codex/hooks.json":           {Data: []byte("{\"hooks\":{}}\n")},
			"templates/gitignore/Go.gitignore":            {Data: []byte("bin/\n")},
			"templates/golden/go-cli-cobra/main.go.tmpl":  {Data: []byte("package main\n")},
		}}
		init := Initializer{Writer: writer, Runner: runner}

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

		if err := init.Run(context.Background(), tempDir, vars); err != nil {
			t.Fatalf("Run() error = %v", err)
		}

		for _, emptyDir := range []string{"claude", "codex"} {
			target := filepath.Join(tempDir, emptyDir)
			if _, err := os.Stat(target); !os.IsNotExist(err) {
				t.Errorf("empty tool directory %q was not removed", emptyDir)
			}
		}

		opencodeDir := filepath.Join(tempDir, "opencode")
		info, err := os.Stat(opencodeDir)
		if err != nil || !info.IsDir() {
			t.Errorf("expected non-empty tool directory %q to be preserved: %v", opencodeDir, err)
		}
		opencodeFile := filepath.Join(opencodeDir, "plugin.js")
		if _, err := os.Stat(opencodeFile); err != nil {
			t.Errorf("expected non-empty tool file %q to be preserved: %v", opencodeFile, err)
		}
	})
}

func TestInitializeFitnessFunctions(t *testing.T) {
	t.Parallel()

	newWriter := func() scaffold.Writer {
		return scaffold.Writer{Assets: fstest.MapFS{
			"templates/common/AGENTS.md.tmpl": {Data: []byte("Project {{.ProjectName}}\n")},
			"templates/common/gitignore.base": {Data: []byte(".DS_Store\n")},
			"templates/seed/skills.json.tmpl": {
				Data: []byte("{\"skills\":[\"golang-cli\",\"mise\"]}\n"),
			},
			"templates/common/forge/hooks/secret-scan.sh": {Data: []byte("#!/usr/bin/env bash\n")},
			"templates/common/codex/hooks.json":           {Data: []byte("{\"hooks\":{}}\n")},
			"templates/gitignore/Go.gitignore":            {Data: []byte("bin/\n")},
			"templates/golden/go-cli-cobra/main.go.tmpl":  {Data: []byte("package main\n")},
		}}
	}

	resolveVars := func(t *testing.T) project.Variables {
		t.Helper()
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
		return vars
	}

	t.Run("records onboarding step in order", func(t *testing.T) {
		t.Parallel()

		tempDir := t.TempDir()
		runner := &recordingRunner{}
		init := Initializer{Writer: newWriter(), Runner: runner}
		vars := resolveVars(t)

		if err := init.Run(context.Background(), tempDir, vars); err != nil {
			t.Fatalf("Run() error = %v", err)
		}

		assertRecordedStepArgs(t, runner.steps, "fitness functions onboard", "client", "onboard", "--enforcement", "advisory")

		var onboardStep *recordedStep
		for i := range runner.steps {
			if runner.steps[i].name == "fitness functions onboard" {
				onboardStep = &runner.steps[i]
				break
			}
		}
		if onboardStep == nil {
			t.Fatalf("step %q not recorded", "fitness functions onboard")
		}
		if onboardStep.command != "agent-fitness-functions" {
			t.Errorf("step %q command = %q, want \"agent-fitness-functions\"", "fitness functions onboard", onboardStep.command)
		}

		stepNames := runner.stepNames()
		lefthookIdx := slices.Index(stepNames, "lefthook install")
		fitnessIdx := slices.Index(stepNames, "fitness functions onboard")
		gitAddIdx := slices.Index(stepNames, "git add")
		gitCommitIdx := slices.Index(stepNames, "git commit")

		if lefthookIdx == -1 {
			t.Fatalf("step \"lefthook install\" not found: %#v", stepNames)
		}
		if fitnessIdx == -1 {
			t.Fatalf("step \"fitness functions onboard\" not found: %#v", stepNames)
		}
		if gitAddIdx == -1 {
			t.Fatalf("step \"git add\" not found: %#v", stepNames)
		}
		if gitCommitIdx == -1 {
			t.Fatalf("step \"git commit\" not found: %#v", stepNames)
		}
		if !(lefthookIdx < fitnessIdx && fitnessIdx < gitAddIdx && fitnessIdx < gitCommitIdx) {
			t.Fatalf("expected step order lefthook install (%d) < fitness functions onboard (%d) < git add (%d) / git commit (%d)",
				lefthookIdx, fitnessIdx, gitAddIdx, gitCommitIdx)
		}
	})

	t.Run("advisory failure does not abort init", func(t *testing.T) {
		t.Parallel()

		tempDir := t.TempDir()
		runner := &recordingRunner{
			failRun: func(step string, command string, args []string) error {
				if command == "agent-fitness-functions" || step == "fitness functions onboard" {
					return errors.New("agent-fitness-functions unavailable")
				}
				return nil
			},
		}
		init := Initializer{Writer: newWriter(), Runner: runner}
		vars := resolveVars(t)

		if err := init.Run(context.Background(), tempDir, vars); err != nil {
			t.Fatalf("Run() error = %v, want nil", err)
		}

		if !hasStep(runner.steps, "fitness functions onboard") {
			t.Fatalf("step %q not recorded", "fitness functions onboard")
		}
		if !hasStep(runner.steps, "git commit") {
			t.Fatalf("step %q not recorded after advisory failure", "git commit")
		}
	})
}

// The agent add-on is an init input, so it is recorded in the manifest; a
// repo scaffolded without one keeps the manifest it had before the field
// existed.
func TestInitializerRecordsAgentAddonInManifest(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct{ agent, wantField string }{
		{agent: "pi", wantField: `"agent": "pi"`},
		{agent: "", wantField: ""},
	} {
		t.Run("agent="+tc.agent, func(t *testing.T) {
			t.Parallel()

			tempDir := t.TempDir()
			writer := scaffold.Writer{Assets: fstest.MapFS{
				"templates/common/AGENTS.md.tmpl":             {Data: []byte("Project {{.ProjectName}}\n")},
				"templates/common/gitignore.base":             {Data: []byte(".DS_Store\n")},
				"templates/seed/skills.json.tmpl":             {Data: []byte("{\"skills\":[\"golang-cli\"]}\n")},
				"templates/common/forge/hooks/secret-scan.sh": {Data: []byte("#!/usr/bin/env bash\n")},
				"templates/common/codex/hooks.json":           {Data: []byte("{\"hooks\":{}}\n")},
				"templates/gitignore/Go.gitignore":            {Data: []byte("bin/\n")},
				"templates/golden/go-cli-cobra/main.go.tmpl":  {Data: []byte("package main\n")},
				"templates/addons/pi/common/AGENT.md":         {Data: []byte("# Pi agent\n")},
			}}
			init := Initializer{Writer: writer, Runner: &recordingRunner{}}

			vars, err := project.ResolveVariables(project.Input{
				ProjectName: "Sample App",
				Language:    "go",
				ProjectType: "cli",
				Stack:       "go-cli-cobra",
				Agent:       tc.agent,
				AuthorName:  "Ada Lovelace",
				AuthorEmail: "ada@example.com",
				Remote:      project.RemoteNone,
			})
			if err != nil {
				t.Fatalf("ResolveVariables() error = %v", err)
			}
			if err := init.Run(context.Background(), tempDir, vars); err != nil {
				t.Fatalf("Run() error = %v", err)
			}

			m, err := upgrade.ReadManifest(tempDir)
			if err != nil {
				t.Fatalf("ReadManifest() error = %v", err)
			}
			if m.Agent != tc.agent {
				t.Fatalf("manifest agent = %q, want %q", m.Agent, tc.agent)
			}

			raw, err := os.ReadFile(filepath.Join(tempDir, ".forge", "manifest.json"))
			if err != nil {
				t.Fatal(err)
			}
			if tc.wantField == "" && strings.Contains(string(raw), `"agent"`) {
				t.Fatalf("manifest without an add-on must omit the agent field:\n%s", raw)
			}
			if tc.wantField != "" && !strings.Contains(string(raw), tc.wantField) {
				t.Fatalf("manifest missing %s:\n%s", tc.wantField, raw)
			}
		})
	}
}

func TestInitialCommitTracksForgeHooksAndIgnoresAgentDotDirs(t *testing.T) {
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

	runner := delegate.ExecRunner{}
	ctx := context.Background()
	if err := runner.Run(ctx, tempDir, "git init", "git", "init", "-b", "main"); err != nil {
		t.Fatalf("git init error = %v", err)
	}
	if err := runner.Run(ctx, tempDir, "git identity name", "git", "config", "user.name", vars.AuthorName); err != nil {
		t.Fatalf("git config user.name error = %v", err)
	}
	if err := runner.Run(ctx, tempDir, "git identity email", "git", "config", "user.email", vars.AuthorEmail); err != nil {
		t.Fatalf("git config user.email error = %v", err)
	}

	writer := scaffold.Writer{Assets: forge.Assets()}
	if err := writer.Write(tempDir, vars); err != nil {
		t.Fatalf("Writer.Write() error = %v", err)
	}
	if err := upgrade.Stamp(tempDir, upgrade.Manifest{
		Language: vars.Language,
		Stack:    vars.Stack,
	}); err != nil {
		t.Fatalf("upgrade.Stamp() error = %v", err)
	}

	// Simulate runtime agent skills and macOS Finder clutter generated before commit.
	untrackedFixtures := []string{
		".agents/skills/plannotator-compound/scripts/extract_exit_plan_mode_outcomes.py",
		".claude/skills/plannotator-compound/scripts/extract_exit_plan_mode_outcomes.py",
		".cursor/rules/example.mdc",
		".DS_Store",
		"src/.DS_Store",
	}
	for _, rel := range untrackedFixtures {
		full := filepath.Join(tempDir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatalf("MkdirAll(%s) error = %v", rel, err)
		}
		if err := os.WriteFile(full, []byte("fixture\n"), 0o644); err != nil {
			t.Fatalf("WriteFile(%s) error = %v", rel, err)
		}
	}

	if err := remote.Publish(ctx, runner, tempDir, remote.PublishOptions{
		RepoName: vars.RepoSlug,
		Remote:   project.RemoteNone,
	}); err != nil {
		t.Fatalf("remote.Publish() error = %v", err)
	}

	out, err := exec.Command("git", "-C", tempDir, "ls-files").CombinedOutput()
	if err != nil {
		t.Fatalf("git ls-files error = %v\n%s", err, out)
	}
	tracked := strings.Fields(string(out))

	for _, mustTrack := range []string{
		".forge/hooks/secret-scan.sh",
		".forge/manifest.json",
		".gitignore",
	} {
		if !slices.Contains(tracked, mustTrack) {
			t.Errorf("expected %q to be tracked in initial commit, got:\n%s", mustTrack, out)
		}
	}

	hasSrc := false
	for _, file := range tracked {
		if strings.HasPrefix(file, "src/") {
			hasSrc = true
		}
		for _, forbiddenPrefix := range []string{".agents/", ".claude/", ".codex/", ".cursor/", ".opencode/"} {
			if strings.HasPrefix(file, forbiddenPrefix) {
				t.Errorf("tracked file %q must be gitignored (prefix %q)", file, forbiddenPrefix)
			}
		}
		if file == "opencode.jsonc" || filepath.Base(file) == ".DS_Store" {
			t.Errorf("tracked file %q must not be committed", file)
		}
	}
	if !hasSrc {
		t.Errorf("expected at least one tracked file under src/, got:\n%s", out)
	}
}

func TestInitializerRegistersAPMDependenciesBetweenInitAndSync(t *testing.T) {
	t.Parallel()

	tempDir := t.TempDir()
	runner := &recordingRunner{}
	writer := scaffold.Writer{Assets: fstest.MapFS{
		"templates/common/AGENTS.md.tmpl":             {Data: []byte("Project {{.ProjectName}}\n")},
		"templates/common/gitignore.base":             {Data: []byte(".DS_Store\n")},
		"templates/seed/skills.json.tmpl":             {Data: []byte("{\"skills\":[\"mise\"],\"apm\":[\"AvogadroSG1/go-skills\"]}\n")},
		"templates/common/forge/hooks/secret-scan.sh": {Data: []byte("#!/usr/bin/env bash\n")},
		"templates/common/codex/hooks.json":           {Data: []byte("{\"hooks\":{}}\n")},
		"templates/gitignore/Go.gitignore":            {Data: []byte("bin/\n")},
		"templates/golden/go-cli-cobra/main.go.tmpl":  {Data: []byte("package main\n")},
	}}
	init := Initializer{Writer: writer, Runner: runner}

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

	if err := init.Run(context.Background(), tempDir, vars); err != nil {
		t.Fatalf("Run() error = %v", err)
	}

	assertRecordedStepArgs(t, runner.steps, "apm install", "install", "AvogadroSG1/go-skills")

	initIdx := slices.Index(runner.stepNames(), "instill init")
	apmIdx := slices.Index(runner.stepNames(), "apm install")
	syncIdx := slices.Index(runner.stepNames(), "instill sync")
	if initIdx == -1 || apmIdx == -1 || syncIdx == -1 {
		t.Fatalf("missing steps in %#v", runner.stepNames())
	}
	if !(initIdx < apmIdx && apmIdx < syncIdx) {
		t.Fatalf("expected instill init < apm install < instill sync, got %d, %d, %d", initIdx, apmIdx, syncIdx)
	}
}

func TestRunAPMInstallFallsBackToPerDependencyWhenCombinedInstallFails(t *testing.T) {
	t.Parallel()

	runner := &recordingRunner{
		failRun: func(step string, command string, args []string) error {
			if command != "apm" {
				return nil
			}
			if step == "apm install" {
				return errors.New("combined install failed")
			}
			if lastArg(args) == "Example/broken" {
				return errors.New("not found")
			}
			return nil
		},
	}

	registered, err := runAPMInstall(context.Background(), runner, t.TempDir(),
		[]string{"AvogadroSG1/go-skills", "Example/broken"})
	if err != nil {
		t.Fatalf("runAPMInstall() error = %v", err)
	}
	if !slices.Equal(registered, []string{"AvogadroSG1/go-skills"}) {
		t.Fatalf("registered = %v, want [AvogadroSG1/go-skills]", registered)
	}
	assertRecordedStepArgs(t, runner.steps, "apm install (AvogadroSG1/go-skills)", "install", "AvogadroSG1/go-skills")
	assertRecordedStepArgs(t, runner.steps, "apm install (Example/broken)", "install", "Example/broken")
}
