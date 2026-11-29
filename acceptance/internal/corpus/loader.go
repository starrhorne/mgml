package corpus

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"

	"github.com/starrhorne/mgml"
)

// MapLoader is the suite-owned include loader used for loader type "custom".
// It proves that an implementation honours arbitrary user-supplied
// mgml.IncludeLoader values.
type MapLoader map[string]string

// Resolve returns the content stored under path, or a LoaderNotFound error.
func (m MapLoader) Resolve(path string) (string, error) {
	if s, ok := m[path]; ok {
		return s, nil
	}
	return "", &mgml.LoaderError{Path: path, Reason: mgml.LoaderNotFound}
}

// Loader digests identify the content a loader can serve. They are used by
// the fake compiler to address goldens by (input, loader) and must be
// computed identically from a manifest spec and from loader values.

// DigestNoop is the digest of a nil/noop loader.
const DigestNoop = "noop"

// DigestLocalMissing is the digest of a local loader whose root is missing.
const DigestLocalMissing = "local:missing"

type hasher struct{ h [][]byte }

func (d *hasher) add(parts ...string) {
	for _, p := range parts {
		d.h = append(d.h, []byte(p))
	}
}

func (d *hasher) sum(prefix string) string {
	s := sha256.New()
	var n [8]byte
	for _, b := range d.h {
		binary.BigEndian.PutUint64(n[:], uint64(len(b)))
		s.Write(n[:])
		s.Write(b)
	}
	return prefix + hex.EncodeToString(s.Sum(nil))
}

// DigestMap digests a memory/custom loader map.
func DigestMap(m map[string]string) string {
	var d hasher
	for _, k := range sortedKeys(m) {
		d.add(k, m[k])
	}
	return d.sum("map:")
}

// DigestLocal digests the tree under a local loader root.
func DigestLocal(root string) (string, error) {
	st, err := os.Stat(root)
	if errors.Is(err, fs.ErrNotExist) {
		return DigestLocalMissing, nil
	}
	if err != nil {
		return "", err
	}
	if !st.IsDir() {
		return "", fmt.Errorf("local loader root %s is not a directory", root)
	}
	type entry struct{ rel, kind, data string }
	var entries []entry
	err = filepath.WalkDir(root, func(p string, de fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if p == root {
			return nil
		}
		rel, err := filepath.Rel(root, p)
		if err != nil {
			return err
		}
		rel = filepath.ToSlash(rel)
		if de.IsDir() {
			entries = append(entries, entry{rel, "d", ""})
			return nil
		}
		data, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		entries = append(entries, entry{rel, "f", string(data)})
		return nil
	})
	if err != nil {
		return "", err
	}
	sort.Slice(entries, func(i, j int) bool { return entries[i].rel < entries[j].rel })
	var d hasher
	for _, e := range entries {
		d.add(e.kind, e.rel, e.data)
	}
	return d.sum("local:"), nil
}

// RouteDigest is one (prefix, sub-loader digest) pair of a multi loader.
type RouteDigest struct{ Prefix, Digest string }

// DigestMulti digests the ordered routes of a multi loader.
func DigestMulti(routes []RouteDigest) string {
	var d hasher
	for _, r := range routes {
		d.add(r.Prefix, r.Digest)
	}
	return d.sum("multi:")
}

// SpecDigest computes the loader digest of a manifest loader spec (nil spec
// == no loader).
func SpecDigest(s *LoaderSpec, caseDir string) (string, error) {
	if s == nil {
		return DigestNoop, nil
	}
	switch s.Type {
	case "noop":
		return DigestNoop, nil
	case "memory", "custom":
		m, err := ResolveFiles(s, caseDir)
		if err != nil {
			return "", err
		}
		return DigestMap(m), nil
	case "local":
		return DigestLocal(LocalRoot(s, caseDir))
	case "multi":
		routes := make([]RouteDigest, 0, len(s.Routes))
		for _, r := range s.Routes {
			sub, err := SpecDigest(r.Loader, caseDir)
			if err != nil {
				return "", err
			}
			routes = append(routes, RouteDigest{Prefix: *r.Prefix, Digest: sub})
		}
		return DigestMulti(routes), nil
	}
	return "", fmt.Errorf("unknown loader type %q", s.Type)
}
