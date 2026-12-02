package audit

import (
	"context"
	"encoding/json"
	"testing"
)

func fill(t *testing.T, n int) (*Log, *MemStore) {
	t.Helper()
	ms := NewMemStore()
	l := New(ms)
	for i := 0; i < n; i++ {
		if err := l.Record(context.Background(), Event{Actor: "u1", Action: "grant.add", Project: "bcas",
			Detail: map[string]any{"i": i}}); err != nil {
			t.Fatal(err)
		}
	}
	return l, ms
}

func TestCleanChainVerifies(t *testing.T) {
	l, _ := fill(t, 5)
	res, err := l.Verify(context.Background())
	if err != nil || !res.OK || res.Rows != 5 {
		t.Fatalf("%+v %v", res, err)
	}
}

func TestEmptyChainVerifies(t *testing.T) {
	res := Verify(nil)
	if !res.OK {
		t.Fatal("empty chain must verify")
	}
}

func TestEditedRowIsReportedFirst(t *testing.T) {
	l, ms := fill(t, 5)
	ms.Rows()[2].Action = "grant.remove" // tamper with row 3
	res, _ := l.Verify(context.Background())
	if res.OK || res.FirstBad != 3 {
		t.Fatalf("want first bad = 3, got %+v", res)
	}
}

func TestEditedDetailIsDetected(t *testing.T) {
	l, ms := fill(t, 3)
	ms.Rows()[1].Detail = json.RawMessage(`{"i":99}`)
	if res, _ := l.Verify(context.Background()); res.OK || res.FirstBad != 2 {
		t.Fatalf("%+v", res)
	}
}

func TestDeletedRowIsDetected(t *testing.T) {
	l, ms := fill(t, 4)
	ms.rows = append(ms.rows[:1], ms.rows[2:]...) // remove row 2
	if res, _ := l.Verify(context.Background()); res.OK || res.FirstBad != 3 {
		t.Fatalf("%+v", res)
	}
}

func TestRecomputedHashOfTamperedRowStillBreaksNextLink(t *testing.T) {
	l, ms := fill(t, 4)
	r := &ms.Rows()[1]
	r.Action = "x"
	r.RowHash = Hash(*r) // attacker fixes the row hash, but not the next row's prev_hash
	if res, _ := l.Verify(context.Background()); res.OK || res.FirstBad != 3 {
		t.Fatalf("%+v", res)
	}
}

// PostgreSQL jsonb reorders keys and changes whitespace; the hash must not depend on either.
func TestHashIgnoresJSONKeyOrderAndSpacing(t *testing.T) {
	base := Row{Seq: 1, Actor: "u", Action: "a", PrevHash: GenesisHash}
	a, b := base, base
	a.Detail = json.RawMessage(`{"b":1,"a":{"y":2,"x":[1,2]}}`)
	b.Detail = json.RawMessage(`{ "a" : {"x":[1, 2], "y":2}, "b": 1 }`)
	if string(Hash(a)) != string(Hash(b)) {
		t.Fatal("hash differs for equivalent JSON")
	}
	b.Detail = json.RawMessage(`{"a":{"x":[1,2],"y":3},"b":1}`)
	if string(Hash(a)) == string(Hash(b)) {
		t.Fatal("hash equal for different JSON")
	}
}

func TestActionRequired(t *testing.T) {
	l := New(NewMemStore())
	if err := l.Record(context.Background(), Event{}); err != ErrEmptyAction {
		t.Fatalf("err = %v", err)
	}
}
