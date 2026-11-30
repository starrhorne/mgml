package mgml

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"
)

type memoryLoader map[string]string

// NewMemoryLoader returns a loader that looks paths up by exact key.
func NewMemoryLoader(files map[string]string) IncludeLoader {
	m := make(memoryLoader, len(files))
	for k, v := range files {
		m[k] = v
	}
	return m
}

func (m memoryLoader) Resolve(path string) (string, error) {
	if v, ok := m[path]; ok {
		return v, nil
	}
	return "", &LoaderError{Path: path, Reason: LoaderNotFound}
}

type multiLoader []LoaderRoute

// NewMultiLoader returns a loader dispatching to the first route whose
// Prefix is a prefix of the path.
func NewMultiLoader(routes []LoaderRoute) IncludeLoader {
	return multiLoader(append([]LoaderRoute(nil), routes...))
}

func (m multiLoader) Resolve(path string) (string, error) {
	for _, r := range m {
		if strings.HasPrefix(path, r.Prefix) {
			if r.Loader == nil {
				return "", &LoaderError{Path: path, Reason: LoaderNotFound}
			}
			return r.Loader.Resolve(path)
		}
	}
	return "", &LoaderError{Path: path, Reason: LoaderNoMatchingLoader}
}

type localLoader struct{ root string }

// NewLocalLoader returns a loader reading files under root.
func NewLocalLoader(root string) IncludeLoader { return localLoader{root: root} }

func (l localLoader) Resolve(path string) (string, error) {
	fail := func(reason LoaderErrorReason, err error) (string, error) {
		return "", &LoaderError{Path: path, Reason: reason, Err: err}
	}
	notFoundOr := func(err error) (string, error) {
		if errors.Is(err, fs.ErrNotExist) {
			return fail(LoaderNotFound, err)
		}
		return fail(LoaderUnreadable, err)
	}
	root, err := filepath.Abs(l.root)
	if err != nil {
		return fail(LoaderUnreadable, err)
	}
	root, err = filepath.EvalSymlinks(root)
	if err != nil {
		return notFoundOr(err)
	}
	rest := path
	for strings.HasPrefix(rest, "file:///") {
		rest = strings.TrimPrefix(rest, "file:///")
	}
	var full string
	if filepath.IsAbs(rest) {
		full = rest
	} else {
		full = filepath.Join(root, rest)
	}
	full, err = filepath.EvalSymlinks(full)
	if err != nil {
		return notFoundOr(err)
	}
	rel, err := filepath.Rel(root, full)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return fail(LoaderNotFound, nil)
	}
	data, err := os.ReadFile(full)
	if err != nil {
		return fail(LoaderUnreadable, err)
	}
	if !utf8.Valid(data) {
		return fail(LoaderUnreadable, errors.New("invalid UTF-8"))
	}
	return string(data), nil
}
