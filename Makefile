.PHONY: test golden golden-check

GOLDENGEN = cargo run --quiet --release --manifest-path tools/goldengen/Cargo.toml --

test:
	go vet ./... && go test ./...

# Regenerate every golden file from the pinned mrml.
golden:
	$(GOLDENGEN) --root acceptance/testdata/cases

# Fail if any golden file is missing, stale or extra.
golden-check:
	$(GOLDENGEN) --root acceptance/testdata/cases --check
