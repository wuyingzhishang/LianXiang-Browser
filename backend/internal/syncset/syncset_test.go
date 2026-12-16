package syncset

import (
	"github.com/google/uuid"
	"testing"
)

func TestEncryptedConcurrentEdits(t *testing.T) {
	s, _ := NewKey()
	k, _ := Parse(s)
	p := Profile{ID: uuid.NewString(), Name: "a", Direct: true}
	batch := func(name string, parents ...string) Batch {
		v := p
		v.Name = name
		return Batch{Device: uuid.NewString(), Changes: []Change{{v, parents}}}
	}
	data, err := k.Seal(batch("a"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err = k.Open(data); err != nil {
		t.Fatal(err)
	}
	data[15] ^= 1
	if _, err = k.Open(data); err == nil {
		t.Fatal("tamper")
	}
	graph := map[string]Batch{"a": batch("a"), "b": batch("b", "a"), "c": batch("c", "a")}
	h, err := Build(graph)
	if err != nil || Action(p, h[p.ID], Base{}) != "conflict" {
		t.Fatal(h, err)
	}
	graph["d"] = batch("d", "b", "c")
	h, err = Build(graph)
	if err != nil || Action(p, h[p.ID], Base{"a", Content(p)}) != "download" {
		t.Fatal(h, err)
	}
	if Action(Profile{}, h[p.ID], Base{"a", Content(p)}) != "removed" {
		t.Fatal("resurrected local deletion")
	}
	delete(graph, "a")
	if _, err = Build(graph); err == nil {
		t.Fatal("missing ancestor")
	}
	graph["a"] = batch("a", "d")
	if _, err = Build(graph); err == nil {
		t.Fatal("cycle")
	}
}
