package front

// exprTable is the expression id table of the function being parsed (Rust
// naga's lookup_expression). SPIR-V result ids are dense, below the bound
// the module header declares, so the table is a slice indexed by id. Each
// entry carries the generation it was stored in: reset starts a new
// generation, which empties the table for the next function without
// touching its entries. An id the slice does not cover (a bound larger than
// the module could define, or an id at or above it) goes to a map.
type exprTable struct {
	entries []exprTableEntry
	// limit is the first id the slice does not cover.
	limit uint32
	gen   uint32
	// overflow holds the entries of ids at or above limit.
	overflow map[uint32]lookupExpression
}

type exprTableEntry struct {
	lookupExpression
	gen uint32
}

// init sizes the table for a module: ids below bound go in the slice, but
// never more of them than the module has words, since each id is defined by
// an instruction of its own. A header with an absurd bound thus costs no
// more memory than the module's size.
func (t *exprTable) init(bound uint32, words int) {
	limit := bound
	if words >= 0 && uint64(limit) > uint64(words) {
		limit = uint32(words)
	}
	t.limit = limit
	t.entries = nil
	t.overflow = nil
	t.gen = 1
}

// reset empties the table.
func (t *exprTable) reset() {
	t.gen++
	if t.gen == 0 {
		// The generation counter wrapped: entries of an old generation could
		// look current, so clear them once.
		clear(t.entries)
		t.gen = 1
	}
	clear(t.overflow)
}

// get returns the entry of an id, false when the id has none.
func (t *exprTable) get(id uint32) (lookupExpression, bool) {
	if id < uint32(len(t.entries)) {
		e := &t.entries[id]
		if e.gen == t.gen {
			return e.lookupExpression, true
		}
		return lookupExpression{}, false
	}
	if id < t.limit {
		return lookupExpression{}, false
	}
	v, ok := t.overflow[id]
	return v, ok
}

// set stores the entry of an id, replacing any earlier one.
func (t *exprTable) set(id uint32, v lookupExpression) {
	if id < t.limit {
		if id >= uint32(len(t.entries)) {
			n := max(2*len(t.entries), int(id)+1, 64)
			n = min(n, int(t.limit))
			grown := make([]exprTableEntry, n)
			copy(grown, t.entries)
			t.entries = grown
		}
		t.entries[id] = exprTableEntry{lookupExpression: v, gen: t.gen}
		return
	}
	if t.overflow == nil {
		t.overflow = make(map[uint32]lookupExpression)
	}
	t.overflow[id] = v
}
