# OpenSSF Best Practices Badge — Evidence

This document maps **repo-side evidence** for the [OpenSSF Best Practices
Badge](https://www.bestpractices.dev/) criteria. It is an honest inventory of
what exists in this repository; it is **not** a claim that the badge has been
awarded, a fabricated score, or a certification.

> **Human submit flag:** A human maintainer must register the project at
> <https://www.bestpractices.dev/>, answer the questionnaire truthfully using
> the evidence below, and **submit** it. No automated tool in this repo submits
> anything. This file is not a badge; no badge is added to `README.md`. Any
> "passing"/"gold" status is only true after the OpenSSF Best Practices service
> confirms it for `https://github.com/laststate/trace`.

## How to submit (human)

1. Go to <https://www.bestpractices.dev/projects/new>.
2. Enter `https://github.com/laststate/trace`.
3. Answer each criterion; cite the evidence below.
4. Save/submit. Obtain the resulting badge URL from the service and (only then)
   add it to `README.md`. Do not add a badge before the service confirms.

## Evidence inventory

### Basics

| Criterion | Evidence in repo |
|---|---|
| Project homepage | `README.md`; repository `https://github.com/laststate/trace` |
| Basic documentation | `README.md`, `docs/`, `CONTRIBUTING.md`, `docs/PRODUCT.md`, `docs/ARCHITECTURE.md` |
| FLOSS license | `LICENSE` (Apache-2.0); `LICENSING.md`, `COMMERCIAL_LICENSE.md` (dual) |
| Public version-controlled source | public repo, `main`, full history |
| Unique version numbering | semver tags `v*`, `CHANGELOG.md`, release workflow validates `vMAJOR.MINOR.PATCH` |
| Release notes | `CHANGELOG.md`, `docs/CHANGELOG.md` |
| Bug reporting | `CONTRIBUTING.md`, `.github/ISSUE_TEMPLATE/`, `SUPPORT.md` |

### Change control

| Criterion | Evidence |
|---|---|
| Public version control | git, public repo |
| Distributed version control | git; PRs via `CONTRIBUTING.md`; `.github/pull_request_template.md` |
| Unique version per release | semver `v*` tags; `CHANGELOG.md`; `release.yml` `check-tag` |
| Changelog | `CHANGELOG.md`; `docs/CHANGELOG.md` |

### Reporting

| Criterion | Evidence |
|---|---|
| Bug tracker | GitHub Issues + `.github/ISSUE_TEMPLATE/` |
| Security report process | `SECURITY.md`, `.well-known/security.txt`, GitHub Private Vulnerability Reporting |
| Security response | `SECURITY.md` incident response (48h ack, patch, disclosure timeline) |

### Quality

| Criterion | Evidence |
|---|---|
| Build system | `go build ./...`, `Dockerfile`, `Makefile`-free `go`, `web/npm run build` |
| Automated test suite | `go test ./...`, `web/npm test`, `web/npm run test:e2e` (Playwright); `internal/lep/protocol_vectors_test.go` |
| New functionality tested | CI runs full tests; `CONTRIBUTING.md`; tests co-located `*_test.go` |
| Warnings flags | `go vet ./...`, `gofmt`, CodeQL `security-extended`, `govulncheck` |
| Sanitizers / fuzzing | native Go fuzz (`internal/lep/fuzz_test.go`), ClusterFuzzLite `.clusterfuzzlite/` + `cflite-*.yml`, CI `go test -race` |

### Security

| Criterion | Evidence |
|---|---|
| Secure design | `SECURITY.md` (auth, sessions, crypto, hardening), `docs/SELF_HOSTING.md`, `docs/SAML.md`, `docs/SCIM_HIBP.md` |
| Secure coding | `go vet`, `gofmt`, CodeQL, `govulncheck`, Trivy, `gitleaks` secret scan, `internal/secretbox`, constant-time compare, SSRF checks (`internal/webhook`) |
| Crypto | AES-GCM (`TRACE_SECRETS_KEY`), `golang.org/x/crypto`, `internal/secretbox`, `goxmldsig`, `pquerna/otp`, k-anonymity HIBP, no insecure defaults in production `ValidateProduction()` |
| No unpatched vulns | `govulncheck` CI gate, `govulncheck` re-run here, `go.mod`/`go.sum` + `web/package-lock.json`, Dependabot, OSV scanning (Scorecard `Vulnerabilities`) |
| Signed releases | SLSA L3 `slsa-github-generator` scaffolding + `checksums.sha256`; **cannot be earned locally** (requires a signed `v*` tag release in CI) |
| SBOM | `SBOM.spdx.json` (syft, SPDX-JSON); syft SBOM in CI + release scaffolding |

### Supply-chain security

| Criterion | Evidence |
|---|---|
| `SECURITY.md` | `SECURITY.md` |
| CII/Scorecard | `.github/workflows/scorecard.yml` (`ossf/scorecard-action`, pinned) |
| Dependency update | `.github/dependabot.yml` (gomod, npm, github-actions, weekly) |
| Pinned dependencies | actions pinned to full commit SHA + `# vX`; Docker `FROM image@sha256`; `postgres@sha256`; CFL `base-builder-go@sha256` |
| No dangerous workflows | no `pull_request_target`, no `workflow_run`, no `write-all`, no `toJSON(github)`, no `${{ }}` in `run:` from untrusted context; `permissions: contents: read` |
| SAST | `.github/workflows/codeql.yml` (CodeQL `security-extended`), `govulncheck`, Trivy |
| Secret scanning | `gitleaks` `.github/workflows/secret-scan.yml` + CI step; local `gitleaks detect`; no committed secrets |
| SBOM / provenance | `SBOM.spdx.json`, syft, `anchore/sbom-action`, SLSA `slsa-github-generator`, `provenance: mode=max`, `sbom: true` |
| CODEOWNERS | `.github/CODEOWNERS` |
| Branch protection | **human/org-gated**: require PR review, status checks, signed commits on `main` (cannot be set repo-side in a file) |

## Not claimed

- No OpenSSF Best Practices badge is added; human submission required.
- No Scorecard score/badge is fabricated; `SECURITY-REPORT.md`/`.json` report
  the actual local `scorecard --local` output, which excludes
  repository-host checks (e.g. Branch-Protection, CI-Tests, Code-Review,
  Signed-Releases, Maintained, Contributors, CII-Best-Practices) under
  `--local`.
- SLSA/signed-release scaffolding cannot be earned from a local `--local` run.
