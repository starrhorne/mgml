package acceptance_test

import (
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"
	"testing"

	"github.com/starrhorne/mgml/acceptance"
	"github.com/starrhorne/mgml/acceptance/internal/corpus"
)

// TestCorpusIntegrity checks the corpus layout and the README without cargo:
// naming, manifests, golden file sets, the inlining ban, and the README
// "Structural cases" and "Areas" sections.
func TestCorpusIntegrity(t *testing.T) {
	root := acceptance.DefaultCasesDir()
	cases, problems := corpus.Load(root)
	if len(cases) == 0 {
		t.Fatal("corpus is empty")
	}
	// Per-case problems are subtests named by case id, so that
	// -run 'TestCorpusIntegrity/<area>/' checks one area only.
	for _, p := range problems {
		name := "corpus"
		var le *corpus.LoadError
		if errors.As(p, &le) {
			name = le.Path
		}
		t.Run(name, func(t *testing.T) { t.Error(p) })
	}
	caseDirs := map[string]*corpus.Case{}
	for _, cs := range cases {
		caseDirs[cs.Dir] = cs
	}

	// Layout: only area dirs at the root; only NOTES.md as a file directly in
	// an area; no files in other non-case dirs; fixed entries in case dirs.
	var walk func(t *testing.T, dir, rel string, depth int)
	walk = func(t *testing.T, dir, rel string, depth int) {
		if cs, ok := caseDirs[dir]; ok {
			t.Run(cs.ID, func(t *testing.T) {
				checkCaseDir(t, cs)
				checkNoInlining(t, root, cs)
			})
			return
		}
		entries, err := os.ReadDir(dir)
		if err != nil {
			t.Errorf("%s: %v", rel, err)
			return
		}
		for _, e := range entries {
			childRel := strings.TrimPrefix(rel+"/"+e.Name(), "/")
			if e.IsDir() {
				walk(t, filepath.Join(dir, e.Name()), childRel, depth+1)
				continue
			}
			if depth == 1 && e.Name() == "NOTES.md" {
				continue
			}
			t.Errorf("%s: unexpected file (allowed outside case dirs: <area>/NOTES.md)", childRel)
		}
	}
	walk(t, root, "", 0)

	readme, err := os.ReadFile("README.md")
	if err != nil {
		t.Fatalf("README: %v", err)
	}
	t.Run("readme", func(t *testing.T) {
		checkStructuralSection(t, string(readme), cases)
		checkAreasSection(t, string(readme), cases)
	})
}

var inlineRE = regexp.MustCompile(`inline\s*=\s*["']?inline|css-inline\s*=`)

// checkNoInlining: inlining is out of scope; only error cases may mention it.
func checkNoInlining(t *testing.T, root string, cs *corpus.Case) {
	t.Helper()
	if cs.ExpectError() {
		return
	}
	_ = filepath.WalkDir(cs.Dir, func(p string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if d.Name() == corpus.GoldenDir {
				return filepath.SkipDir
			}
			return nil
		}
		if d.Name() == corpus.ManifestFile {
			return nil
		}
		b, err := os.ReadFile(p)
		if err == nil && inlineRE.Match(b) {
			rel, _ := filepath.Rel(root, p)
			t.Errorf("%s: CSS inlining is not tested by this suite; inline=\"inline\"/css-inline is only allowed in error cases", filepath.ToSlash(rel))
		}
		return nil
	})
}

func checkCaseDir(t *testing.T, cs *corpus.Case) {
	t.Helper()
	entries, err := os.ReadDir(cs.Dir)
	if err != nil {
		t.Errorf("%s: %v", cs.ID, err)
		return
	}
	for _, e := range entries {
		switch name := e.Name(); {
		case (name == corpus.InputMJML || name == corpus.InputJSON || name == corpus.ManifestFile) && !e.IsDir():
		case (name == corpus.FilesDir || name == corpus.GoldenDir) && e.IsDir():
		default:
			t.Errorf("%s: unexpected entry %q (allowed: input.mjml|input.json, case.json, files/, golden/)", cs.ID, name)
		}
	}
	gentries, err := os.ReadDir(filepath.Join(cs.Dir, corpus.GoldenDir))
	if err != nil {
		t.Errorf("%s: golden/: %v (run goldengen)", cs.ID, err)
		return
	}
	var got []string
	for _, e := range gentries {
		if e.IsDir() {
			t.Errorf("%s: unexpected directory golden/%s", cs.ID, e.Name())
			continue
		}
		got = append(got, e.Name())
	}
	want := cs.ExpectedGoldenFiles()
	sort.Strings(got)
	if !slices.Equal(got, want) {
		t.Errorf("%s: golden files %v, want %v (run goldengen)", cs.ID, got, want)
	}
}

// section returns the body of the "## <title>" section of the README.
func section(t *testing.T, readme, title string) string {
	t.Helper()
	head := "\n## " + title + "\n"
	i := strings.Index(readme, head)
	if i < 0 {
		t.Errorf("README has no %q section", "## "+title)
		return ""
	}
	body := readme[i+len(head):]
	if j := strings.Index(body, "\n## "); j >= 0 {
		body = body[:j]
	}
	return body
}

func checkStructuralSection(t *testing.T, readme string, cases []*corpus.Case) {
	body := strings.TrimSpace(section(t, readme, "Structural cases"))
	want := map[string]string{}
	for _, cs := range cases {
		if cs.Structural() {
			want[cs.ID] = *cs.Manifest.Compare.Reason
		}
	}
	// Lines of the form "- `<case-id>`: <reason>"; anything else is prose.
	itemRE := regexp.MustCompile("^- `([^`]+)`: (.+)$")
	got := map[string]string{}
	for _, line := range strings.Split(body, "\n") {
		if m := itemRE.FindStringSubmatch(strings.TrimSpace(line)); m != nil {
			got[m[1]] = m[2]
		}
	}
	if len(want) == 0 {
		if len(got) != 0 || !strings.Contains(body, "\nNone.") && !strings.HasPrefix(body, "None.") {
			t.Errorf("README \"Structural cases\" must say `None.` (no manifest uses structural compare), got %q", body)
		}
		return
	}
	for id, reason := range want {
		g, ok := got[id]
		if !ok {
			t.Errorf("README \"Structural cases\" does not list structural case %s", id)
		} else if !strings.Contains(g, reason) {
			t.Errorf("README \"Structural cases\" entry for %s does not contain its manifest reason %q", id, reason)
		}
	}
	for id := range got {
		if _, ok := want[id]; !ok {
			t.Errorf("README \"Structural cases\" lists %s, whose manifest is not structural", id)
		}
	}
}

func checkAreasSection(t *testing.T, readme string, cases []*corpus.Case) {
	body := section(t, readme, "Areas")
	rowRE := regexp.MustCompile("^\\|\\s*`?([a-z0-9][a-z0-9._-]*)`?\\s*\\|")
	listed := map[string]bool{}
	for _, line := range strings.Split(body, "\n") {
		if m := rowRE.FindStringSubmatch(strings.TrimSpace(line)); m != nil {
			listed[m[1]] = true
		}
	}
	seen := map[string]bool{}
	for _, cs := range cases {
		if !listed[cs.Area] && !seen[cs.Area] {
			t.Errorf("area %q is not listed in the README \"Areas\" table", cs.Area)
		}
		seen[cs.Area] = true
	}
}
