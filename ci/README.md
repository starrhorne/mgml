# CI workflow

`acceptance.yml` is the GitHub Actions workflow for this repository. It runs gofmt, `go vet` and
`go test ./...`, and checks that the goldens are current with `make golden-check`.

It lives here because the automated session that created it could not write to `.github/workflows/`.
To enable it, run `git mv ci/acceptance.yml .github/workflows/acceptance.yml`.
