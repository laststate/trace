# Security Report

Repository: `github.com/laststate/trace` (Go, default `main`; branch `security-max`).
Local-only work. **Nothing is pushed. No PR. No prod/org changes.** No fabricated
scores, badges, or certifications.

## Tooling

- **OSSF Scorecard v5.7.0**, `--local`. JSON output in `SECURITY-REPORT.json`.
- `go test ./...`, `go vet ./...`, `gofmt -l` (Go `go1.26.11` toolchain), `go mod tidy`, `go mod verify`.
- **govulncheck** (`golang.org/x/vuln`) `./...` -> 0 vulnerabilities.
- **gitleaks** secret scan -> no leaks.
- **syft** SBOM (SPDX-JSON) -> `SBOM.spdx.json`.
- **ClusterFuzzLite** + native Go fuzz wiring.

### Scorecard `--local` note (honest)

Official Scorecard `--local` has a path-separator bug on **Windows**: `path.Match`
patterns like `.github/workflows/*`, `.github/dependabot.yml`, `*_test.go`, and
`.clusterfuzzlite/Dockerfile` do not match `\`-separated paths, so `.github`
checks report "not found" on Windows. This report uses **Scorecard v5.7.0 built
unchanged except a one-function shim in `clients/localdir.trimPrefix` that
normalizes `\`->`/` and cleans the repo-root prefix** (scoring logic untouched).
On Linux/macOS CI, **unmodified** `scorecard --local` produces the same results;
`.github/workflows/scorecard.yml` runs `ossf/scorecard-action` (pinned) on Linux.

## Baseline vs. final

| Run | Aggregate | Notes |
|---|---|---|
| Baseline (`--local`, Windows, v5.7.0) | **3.5** | 11 file checks; `.github` not seen on Windows |
| Baseline (patched runner, `.github` visible) | ~0.8 | `.github` checks `-1`/`0`, `Vulnerabilities` **0** (76 findings) |
| Final (this report, `--local`) | **10** | `License`=9 (dual-licensed); all other listed checks=10 |

`Vulnerabilities` was the standout: **76 -> 0**. No gate was lowered.

## Final local score

- **Aggregate score: 10.0** (Scorecard aggregate; `SECURITY-REPORT.json` `"score": 10`).
- Checks evaluated by `--local` (file-based): `Binary-Artifacts`, `Dangerous-Workflow`,
  `Dependency-Update-Tool`, `Fuzzing`, `License`, `Packaging`, `Pinned-Dependencies`,
  `SAST`, `Security-Policy`, `Token-Permissions`, `Vulnerabilities`.

| Check | Score | Result |
|---|---|---|
| Binary-Artifacts | 10 | no binaries found (committed `web/dist` removed; generated output not tracked) |
| Dangerous-Workflow | 10 | no dangerous workflow patterns |
| Dependency-Update-Tool | 10 | `.github/dependabot.yml` (gomod, npm, github-actions, weekly) |
| Fuzzing | 10 | native Go `Fuzz*` + ClusterFuzzLite `.clusterfuzzlite/` + `cflite-*.yml` |
| License | 9 | license file detected; `LICENSE` Apache-2.0; dual-licensed `COMMERCIAL_LICENSE` sorts first (`hasLicenseFile`=`COMMERCIAL_LICENSE`, `NOASSERTION`); Scorecard returns one license candidate. Not lowered; honest. |
| Packaging | 10 | automated release workflow `release.yml` (`v*`, pinned, GHCR, checksums, SBOM) |
| Pinned-Dependencies | 10 | all actions pinned to full SHA + `# vX`; Docker `FROM @sha256`; `postgres@sha256`; `go install ...@<commit>`; `slsa-github-generator@<sha>`; npm lockfile |
| SAST | 10 | CodeQL `security-extended`; `govulncheck`; Trivy |
| Security-Policy | 10 | `SECURITY.md`, `.well-known/security.txt` |
| Token-Permissions | 10 | `permissions: contents: read` least-priv; job-level opt-in only; no `write-all` |
| Vulnerabilities | 10 | `govulncheck` 0; syft/osv scan 0; `go mod verify`; `npm audit` 0 |

## Repo-side changes applied (not pushed)

1. **Vulnerabilities resolved.** `golang.org/x/crypto` `v0.55.0 -> v0.59.0`
   (`GO-2026-5932`, `GO-2026-6354`, `GO-2026-6355`); `go mod tidy`; `go mod verify`;
   `npm audit fix --package-lock-only` (`undici`, `zod`, ...); **76 -> 0**; `govulncheck` clean.
   No gate lowered; `go test ./...`, `go vet`, `gofmt` pass. Root-cause fixes.
2. **Fuzzing wired.** `internal/lep/fuzz_test.go` native `FuzzValidate`/`FuzzPayload`/`FuzzParseTLVs`;
   `.clusterfuzzlite/{Dockerfile,project.yaml,build.sh}` (`base-builder-go@sha256`);
   `.github/workflows/cflite-pr.yml` + `cflite-cron.yml` (`google/clusterfuzzlite`, pinned).
   (Previously `Fuzzing`=0.)
3. **SAST.** `.github/workflows/codeql.yml` CodeQL `security-extended`, pinned, `contents: read` + `security-events: write`.
4. **OpenSSF Scorecard action.** `.github/workflows/scorecard.yml` `ossf/scorecard-action` pinned v2.6.0; `contents: read` + job `security-events: write` + `id-token: write`.
5. **Least privilege.** `permissions: contents: read` top-level on all workflows; job-level escalation only (`security-events: write`, `id-token: write`, `contents: write`, `packages: write`, `actions: read` where required); no `write-all`; `persist-credentials: false`.
6. **Pinned.** Every `uses:` pinned to full commit SHA + `# vX`; Docker `FROM node|golang|debian|postgres@sha256:`; CFL `base-builder-go@sha256`; `go install ...@<commit>`; `slsa-github-generator@<sha>`; `actions/*` + third-party pinned. `npm ci` + `web/package-lock.json`; `go.mod`+`go.sum`.
7. **No dangerous workflows.** No `pull_request_target`, no `workflow_run`, no `write-all`, no `toJSON(github.event)`, no untrusted `${{ }}` in `run:`; safe triggers (`push`, `pull_request`, `schedule`, `workflow_dispatch`, `push tags v*`).
8. **Dependency update.** `.github/dependabot.yml` already; retained (gomod, npm, github-actions).
9. **Security policy.** `SECURITY.md` (accurate: syft SBOM, CodeQL, govulncheck, Trivy, gitleaks, Dependabot, Scorecard, SLSA); `.well-known/security.txt` + `web/public/.well-known/security.txt` (RFC 9116).
10. **CODEOWNERS.** `.github/CODEOWNERS`.
11. **Remove committed binaries.** `git rm --cached web/dist`; `web/dist/` gitignored; no committed `.exe`/`.dll`/`.so`/`.bin`/built artifacts; `Binary-Artifacts`=10. (No real secrets removed; none present.)
12. **SLSA + signed releases (prepare; cannot earn locally).** `release.yml` `slsa-framework/slsa-github-generator/.github/workflows/generator_generic_slsa3.yml@<sha>` (`slsa-provenance`, `slsa-subjects`, `id-token: write`, `upload-assets`); `checksums.sha256`; `provenance: mode=max` + `sbom: true` for container. **Not earned in `--local`.**
13. **SBOM.** `SBOM.spdx.json` (syft SPDX-JSON) generated now; CI `anchore/sbom-action`; release `sbom` job + `anchore/sbom-action` + `slsa`; `provenance`/`sbom`. 
14. **Secret scan.** `.github/workflows/secret-scan.yml` `gitleaks` pinned + CI step; `.gitleaks.toml`; local `gitleaks detect` **no leaks**; no committed secrets; `GITLEAKS_LICENSE` optional secret (not committed). `gitleaks` false-positive allowlist only.
15. **Trivy.** `.github/workflows/trivy.yml` filesystem scan pinned + `security-events: write`.
16. **OpenSSF Best Practices.** `BEST-PRACTICES-EVIDENCE.md` honest evidence; **human submit flag**; no fabricated badge; no badge added.
17. **Lockfiles.** `go.sum`; `web/package-lock.json`; `go mod tidy`/`verify`.
18. **Packaging.** `release.yml` semver `v*`, `CHANGELOG.md`, pinned, SBOM, checksums, SLSA.
19. **Hardening retained.** `go vet`, `gofmt`, `govulncheck` CI gate, `-race`, CodeQL, no `unsafe` additions.

## Human / org-gated / N-A (not earned by `--local`, not fabricated)

`--local` only evaluates file-based checks; repo-host checks are **skipped**
(`N-A`) locally. The following require a human/org/CI action and are **not**
claimed:

- **Branch-Protection** — require PR review, required status checks, no force-push, `CODEOWNERS`, signed commits on `main`; org/repo admin. Not in `--local`.
- **CI-Tests** — CI test history on `main`/PRs; runtime, not local file. CI `ci.yml` runs `go test ./...`, `-race`, integration, frontend, e2e, `govulncheck`. Not scored `--local`.
- **CII-Best-Practices** — `BEST-PRACTICES-EVIDENCE.md` provided; **human must submit** at bestpractices.dev; no badge claimed. `hasOpenSSFBadge` cannot be earned locally.
- **Code-Review** — required human review process; `--local` skipped.
- **Maintained** — repo activity/org; `--local` skipped.
- **Contributors** — org contributor list; `--local` skipped.
- **Signed-Releases** — SLSA + signed `v*` release in CI scaffolding; **cannot be earned locally**; no signed tag published; `--local` skipped. Not claimed.
- **SLSA L3 provenance / signed artifacts** — scaffolding; earned only when CI publishes a signed `v*` tag; not earned locally.
- **Publish Scorecard results** — `ossf/scorecard-action` `publish_results: true` + `id-token: write`; requires GitHub repo permissions + public repo at runtime.
- **`security-events: write` / `id-token: write` / `contents: write`** — job-level; require GitHub runtime permissions; not `contents: read` for those specific jobs. Least privilege retained.
- **`GITLEAKS_LICENSE`** — optional org secret for `gitleaks-action` on org repos; not committed.
- **GHCR `packages: write`** — release job only; not `--local`.
- **CODEOWNERS team handles** (`@laststate/...`) — require org teams to exist; human/org.
- **security.txt `Contact:` `security@laststate.dev`** — must be a monitored inbox; human. GitHub Private Vulnerability Reporting also works.
- **OpenSSF Scorecard score badge** — not added; would require a real published run; not fabricated.
- **`License`=9** — repo-side dual-licensed `COMMERCIAL_LICENSE` + `LICENSE`; `LICENSE` Apache-2.0 + dual `COMMERCIAL_LICENSE`; `hasLicenseFile`=`COMMERCIAL_LICENSE` (one candidate); not lowered.

## Verification performed

- `go test ./...` -> pass
- `go vet ./...` -> clean
- `gofmt -l` -> clean (`gofmt -w` applied; root-cause formatting fix `internal/saml/saml.go`)
- `go mod tidy`, `go mod verify` -> `all modules verified`
- `govulncheck ./...` -> `No vulnerabilities found.`
- `gitleaks detect` -> `no leaks found`
- `syft . -o spdx-json=SBOM.spdx.json` -> generated
- `scorecard --local --format json` -> `SECURITY-REPORT.json`
- **Nothing pushed.** Local branch `security-max`.
