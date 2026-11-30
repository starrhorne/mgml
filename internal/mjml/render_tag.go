package mjml

import "strings"

type kv struct{ k, v string }

// Tag is the HTML tag builder (prelude/render/tag.rs). Output order:
// attributes in insertion order, then class, then style.
type Tag struct {
	name    string
	attrs   []kv     // insertion order; adding an existing key replaces its value in place
	classes []string // ordered set; a duplicate is dropped
	styles  []kv     // no dedup
}

func newTag(name string) *Tag { return &Tag{name: name} }
func tagTable() *Tag          { return newTag("table") }
func tagTableBorderless() *Tag {
	return tagTable().addAttr("border", "0").addAttr("cellpadding", "0").addAttr("cellspacing", "0")
}
func tagTablePresentation() *Tag {
	return tagTableBorderless().addAttr("role", "presentation")
}
func tagTbody() *Tag { return newTag("tbody") }
func tagTr() *Tag    { return newTag("tr") }
func tagTd() *Tag    { return newTag("td") }
func tagDiv() *Tag   { return newTag("div") }

func (t *Tag) addAttr(k, v string) *Tag {
	for i := range t.attrs {
		if t.attrs[i].k == k {
			t.attrs[i].v = v
			return t
		}
	}
	t.attrs = append(t.attrs, kv{k, v})
	return t
}

// maybeAttr: only None is skipped; Some("") gives k="".
func (t *Tag) maybeAttr(k string, v Opt[string]) *Tag {
	if v.OK {
		t.addAttr(k, v.V)
	}
	return t
}

// addClass adds one entry (not split on spaces).
func (t *Tag) addClass(c string) *Tag {
	for _, x := range t.classes {
		if x == c {
			return t
		}
	}
	t.classes = append(t.classes, c)
	return t
}

func (t *Tag) maybeClass(c Opt[string]) *Tag {
	if c.OK {
		t.addClass(c.V)
	}
	return t
}

func (t *Tag) addSuffixedClass(v, suffix string) *Tag { return t.addClass(v + "-" + suffix) }

func (t *Tag) maybeSuffixedClass(v Opt[string], suffix string) *Tag {
	if v.OK {
		t.addSuffixedClass(v.V, suffix)
	}
	return t
}

func (t *Tag) addStyle(k, v string) *Tag {
	t.styles = append(t.styles, kv{k, v})
	return t
}

func (t *Tag) maybeStyle(k string, v Opt[string]) *Tag {
	if v.OK {
		t.addStyle(k, v.V)
	}
	return t
}

func (t *Tag) clone() *Tag {
	return &Tag{
		name:    t.name,
		attrs:   append([]kv(nil), t.attrs...),
		classes: append([]string(nil), t.classes...),
		styles:  append([]kv(nil), t.styles...),
	}
}

func (t *Tag) opening(b *buffer) {
	b.openTag(t.name)
	for _, a := range t.attrs {
		b.pushAttr(a.k, a.v)
	}
	if len(t.classes) > 0 {
		b.pushAttr("class", strings.Join(t.classes, " "))
	}
	if len(t.styles) > 0 {
		var sb strings.Builder
		for _, s := range t.styles {
			sb.WriteString(s.k)
			sb.WriteByte(':')
			sb.WriteString(s.v)
			sb.WriteByte(';')
		}
		b.pushAttr("style", sb.String())
	}
}

func (t *Tag) open(b *buffer)   { t.opening(b); b.closeTag() }
func (t *Tag) close(b *buffer)  { b.endTag(t.name) }
func (t *Tag) closed(b *buffer) { t.opening(b); b.closedTag() }

func (t *Tag) text(b *buffer, s string) {
	t.open(b)
	b.pushStr(s)
	t.close(b)
}

func (t *Tag) with(b *buffer, body func()) {
	t.open(b)
	body()
	t.close(b)
}
