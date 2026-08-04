# Objective and Context

I want to make it possible to run this all from a single .pkb directory, so I can .gitignore it in a repo that isn't pkb-aware. Let's move all pkb-related files into the subdirectory.

PKB currently splits repository metadata across root-level `pkb.toml` and `pkb-state.toml` plus `.pkb/index` and `.pkb/cache.db`. Configuration loading, index state persistence, CLI stats, hooks, tests, and documentation must agree on one `.pkb` layout.

Relevant files:

- `internal/paths/paths.go` — shared repository-relative path definitions.
- `internal/config/config.go` — configuration loading.
- `internal/index/manager.go` — state persistence and candidate filtering.
- `internal/mirror/tree.go` — mirror index location.
- `main.go` — cache location, CLI setup, stats state loading, and usage.
- `internal/config/config_test.go`, `internal/index/manager_test.go`, `main_test.go` — path behavior coverage.
- `hooks/pre-commit`, `.github/workflows/tag-release.yml`, `README.md`, `context.md` — tracked-index automation and user guidance.

# Design

Define the complete layout centrally: `.pkb/config.toml`, `.pkb/state.toml`, `.pkb/index`, and `.pkb/cache.db`. Consumers resolve these paths relative to the discovered Git root. State writes create `.pkb` when needed. Root-level config/state compatibility is intentionally removed so a repository can ignore one directory and keep every PKB-owned file out of version control. The PKB repository itself continues tracking config, state, and mirror artifacts under `.pkb`, while ignoring only the cache.

Invariants:

- Commands work from any directory inside the Git repository.
- PKB never indexes its own `.pkb` metadata.
- A failed reindex does not write the state marker.
- Missing config and state retain their existing default/no-index behavior.
- The derived cache remains untracked while committed-index users can track the rest of `.pkb`.

# Stages

## Centralize and migrate runtime paths

- Goal: all configuration, state, mirror, and cache reads/writes resolve beneath `.pkb`.
- Tests:
  - Configuration is loaded only from `.pkb/config.toml`.
  - Successful reindex writes `.pkb/state.toml`; failed reindex does not.
  - CLI reindex/search/stats works with only the nested configuration.

## Migrate repository integration

- Goal: this repository, its hook, workflow, and documentation use the consolidated layout and explain that local-only users can ignore `/.pkb/`.
- Tests:
  - Build, vet, and all tests pass.
  - Exact-string searches find no active root-level config/state assumptions.
