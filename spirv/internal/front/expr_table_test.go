package front

import "testing"

func TestExprTable(t *testing.T) {
	var tab exprTable
	tab.init(100, 50) // the slice covers ids below 50, the map the rest
	tab.reset()
	for _, id := range []uint32{0, 1, 49, 50, 99, 1 << 30} {
		if _, ok := tab.get(id); ok {
			t.Fatalf("id %d present in an empty table", id)
		}
		tab.set(id, lookupExpression{handle: 7, typeID: id, blockID: 3})
		got, ok := tab.get(id)
		if !ok || got.typeID != id || got.handle != 7 || got.blockID != 3 {
			t.Fatalf("get(%d) = %+v, %v", id, got, ok)
		}
	}
	if len(tab.entries) > 50 {
		t.Errorf("slice grew to %d entries past its limit of 50", len(tab.entries))
	}
	if _, ok := tab.get(2); ok {
		t.Error("id 2 present though never set")
	}
	tab.set(1, lookupExpression{handle: 9})
	if got, _ := tab.get(1); got.handle != 9 {
		t.Errorf("get(1) after overwrite = %+v", got)
	}

	tab.reset()
	for _, id := range []uint32{0, 1, 49, 50, 99, 1 << 30} {
		if _, ok := tab.get(id); ok {
			t.Errorf("id %d survived reset", id)
		}
	}

	// A wrapping generation counter must not revive old entries.
	tab.set(5, lookupExpression{handle: 1})
	tab.gen = ^uint32(0)
	tab.reset()
	if _, ok := tab.get(5); ok {
		t.Error("id 5 survived a generation wrap")
	}

	// A table never sized (bound 0) keeps every id in the map.
	var bare exprTable
	bare.reset()
	bare.set(3, lookupExpression{handle: 4})
	if got, ok := bare.get(3); !ok || got.handle != 4 {
		t.Errorf("unsized table get(3) = %+v, %v", got, ok)
	}
}
