# CI workflow

`acceptance.yml` is the GitHub Actions workflow for this repository. It runs gofmt, `go vet` and
`go test ./...`, and checks that the goldens are current with `make golden-check`.

Before the golden check it runs `make mrml-src`, which fetches mrml commit 22a0237 into
`tools/goldengen/vendor/mrml` and applies the patch series in `tools/goldengen/patches/` (see
"Regenerating goldens" in `acceptance/README.md`). The cache key covers `Cargo.lock`,
`fetch-mrml.sh` and the patches, so any change to the series re-fetches and rebuilds.

It lives here because the automated session that created it could not write to `.github/workflows/`.
To enable it, run `git mv ci/acceptance.yml .github/workflows/acceptance.yml`.
