---
last_validated: 2026-12-13T00:00:00Z
project_type: go-terraform-provider-fork
---

# Agent Instructions: terraform-provider-github

## Overview

`pretty-good-software-org` fork of `integrations/terraform-provider-github` adding enterprise resources (such as
`github_enterprise_billing_budget` and `github_enterprise_audit_log_stream`) and custom `-pgs.N` releases, alongside
PGS locked `mise` and `lefthook` tooling. `CLAUDE.md` is a minimal pointer to this file.

## Routing

- `github/` — Provider resources, data sources, schema definitions, and Go unit/acceptance tests
- `internal/`, `main.go` — Internal provider helpers and plugin entrypoint
- `docs/`, `templates/`, `examples/` — Provider documentation (owned by `tfplugindocs`, do not drift from schemas)
- `mise-tasks/`, `lefthook/`, `.mise*.toml`, `.rumdl.toml`, `.yamllint.yml`, `.golangci*.yml` — Locked toolchain,
  linting, and hook configs
- `ARCHITECTURE.md`, `CONTRIBUTING.md`, `DECISIONS.md`, `RELEASE.md` — Upstream and provider design/release references
- `.github/workflows/tooling.yaml` & `ci.yaml` — Mise tooling checks (Markdown, YAML, actionlint, vulncheck) and Go CI

## Invariants & Gotchas

- **POSIX-only locked toolchain:** Mise locks cover six POSIX targets (Linux ARM64/x64 glibc+musl, macOS ARM64/x64);
  Windows entries are intentionally absent.
- **Strict Go lint on new code:** `.golangci.strict.yml` and CI lint new/changed Go code relative to `git merge-base`.
- **Provider docs generation:** `docs/` is generated/validated via `tfplugindocs` (`GNUmakefile`); keep schema docs in
  sync when adding or modifying resources.
- **Upstream sync hygiene:** Keep PGS additions cleanly isolated so periodic `chore/sync-upstream-main` merges stay
  low-conflict; tag PGS releases as `v<upstream>-pgs.<N>`.

## Commands

```bash
mise run setup:default                # Install locked tools and lefthook hooks
mise run lint:default                 # Aggregate lint (Go, Markdown, YAML, actionlint)
mise run lint:rumdl                   # Run rumdl Markdown linter
mise run check:markdown-format        # Check Markdown formatting
mise run format:markdown              # Format Markdown files
mise run lint:vulncheck               # Run govulncheck on provider dependencies
mise run test:default                 # Run Go unit tests
```

## Git Workflow

Work on a feature branch (never `main`), run `mise run lint:default` (or `lint:rumdl` + `check:markdown-format` for
doc-only changes) and `mise run test:default`, commit with Conventional Commits (`mise exec -- git commit` if hooks
need pinned tools), push, and open a PR.
