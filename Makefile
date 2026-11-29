.PHONY: test golden golden-check mrml-src

GOLDENGEN = cargo run --quiet --release --manifest-path tools/goldengen/Cargo.toml --

test:
	go vet ./... && go test ./...

# Fetch mrml at the pinned revision into tools/goldengen/vendor/mrml and apply
# tools/goldengen/patches/*.patch (skipped when already up to date).
mrml-src:
	tools/goldengen/fetch-mrml.sh

# Regenerate every golden file from the patched, pinned mrml.
golden: mrml-src
	$(GOLDENGEN) --root acceptance/testdata/cases

# Fail if any golden file is missing, stale or extra.
golden-check: mrml-src
	$(GOLDENGEN) --root acceptance/testdata/cases --check
