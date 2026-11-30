package mjml

// omap is an insertion-ordered string-keyed map (IndexMap). Inserting an
// existing key replaces the value and keeps the first position.
type omap[V any] struct {
	keys []string
	vals []V
	idx  map[string]int
}

func (m *omap[V]) Len() int { return len(m.keys) }

// Set inserts or replaces.
func (m *omap[V]) Set(k string, v V) {
	if m.idx == nil {
		m.idx = map[string]int{}
	}
	if i, ok := m.idx[k]; ok {
		m.vals[i] = v
		return
	}
	m.idx[k] = len(m.keys)
	m.keys = append(m.keys, k)
	m.vals = append(m.vals, v)
}

// Get returns the value for k.
func (m *omap[V]) Get(k string) (V, bool) {
	if i, ok := m.idx[k]; ok {
		return m.vals[i], true
	}
	var zero V
	return zero, false
}

// Keys returns the keys in insertion order (read-only).
func (m *omap[V]) Keys() []string { return m.keys }

// At returns the i-th entry.
func (m *omap[V]) At(i int) (string, V) { return m.keys[i], m.vals[i] }

// oset is an insertion-ordered set of strings (IndexSet).
type oset struct {
	items []string
	idx   map[string]struct{}
}

// Add inserts s if absent; it reports whether s was added.
func (s *oset) Add(v string) bool {
	if s.idx == nil {
		s.idx = map[string]struct{}{}
	}
	if _, ok := s.idx[v]; ok {
		return false
	}
	s.idx[v] = struct{}{}
	s.items = append(s.items, v)
	return true
}

// Has reports membership.
func (s *oset) Has(v string) bool { _, ok := s.idx[v]; return ok }

// Len returns the number of items.
func (s *oset) Len() int { return len(s.items) }

// Items returns the items in insertion order (read-only).
func (s *oset) Items() []string { return s.items }
