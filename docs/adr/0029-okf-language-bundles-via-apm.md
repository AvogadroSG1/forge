# OKF language skill bundles registered via APM

**Status:** accepted · 2026-11-22

## Context

ADR-0012 provisions skills through `instill` and `apm`, with the seed in
`templates/seed/skills.json.tmpl`. The seed also installed the language bundles
(`go-skills`, `python-skills`, `dotnet-skills`) as instill plugins through
`instill pick --type plugin`. Those bundles now ship as OKF v0.3 knowledge bundles
(`index.md` + per-category indexes) published as APM packages in `AvogadroSG1/*-skills`.

## Decision

1. The seed gains an `apm` list of OKF repositories selected by language:
   `go` → `AvogadroSG1/go-skills`, `python` → `AvogadroSG1/python-skills`,
   `csharp` → `AvogadroSG1/dotnet-skills`. Databricks is not installed by default.
2. Init registers each `apm` entry with `apm install <owner/repo>` after `instill init`
   and before `instill sync`. `apm install` writes the dependency into `apm.yml`. A
   failing combined install falls back to per-dependency installs, as the plugin step does.
3. The language bundles (`go-skills`, `python-skills`, `dotnet-skills`) are removed from
   the instill plugin list. `ai-workflow/herdr` and `peters-bdd-orchestrator` are removed
   from the seed. Other catalog skills and plugins are unchanged.

ADR-0012 still governs the `apm.yml` + `apm.lock.yaml` contract and the non-fatal bootstrap.
This ADR replaces only its plugin-based provisioning of the language bundles.

## Consequences

- Generated Go, Python and C# repos get their OKF bundle from `apm.yml`, locked in
  `apm.lock.yaml`, rather than from an instill plugin pick.
- `apm install` runs once per language dependency; a missing bundle is skipped, not fatal,
  when a combined install fails and single-item installs still resolve.
- Existing generated repos keep their old plugin entries until migrated by hand or by a
  future `forge upgrade` step.
