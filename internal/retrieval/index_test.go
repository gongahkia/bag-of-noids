package retrieval

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

type countingEmbedder struct{ inputs int }

func (*countingEmbedder) ID() string { return "test/one" }
func (e *countingEmbedder) Embed(_ context.Context, input []string) ([][]float32, error) {
	e.inputs += len(input)
	result := make([][]float32, len(input))
	for i, value := range input {
		vector := make([]float32, 16)
		if len(value) > 0 && value[0] == 'o' {
			vector[0] = 1
		} else {
			vector[1] = 1
		}
		result[i] = vector
	}
	return result, nil
}

func TestIndexIncrementalUpdateAndForget(t *testing.T) {
	state := t.TempDir()
	embedder := &countingEmbedder{}
	docs := []Document{{ID: "first", Text: "olive preference"}, {ID: "second", Text: "tea preference"}}
	search := func(documents []Document) []Hit {
		t.Helper()
		hits, err := Search(context.Background(), state, "memory/global", "olive", documents, embedder, 5)
		if err != nil {
			t.Fatal(err)
		}
		return hits
	}
	if hits := search(docs); len(hits) != 1 || hits[0].ID != "first" {
		t.Fatalf("initial hits: %#v", hits)
	}
	if embedder.inputs != 3 {
		t.Fatalf("first search embedded %d inputs, want 3", embedder.inputs)
	}
	search(docs)
	if embedder.inputs != 4 {
		t.Fatalf("unchanged documents were reembedded: %d", embedder.inputs)
	}
	docs[0].Text = "tea preference"
	if hits := search(docs); len(hits) != 0 {
		t.Fatalf("corrected document retained stale vector: %#v", hits)
	}
	if embedder.inputs != 6 {
		t.Fatalf("correction embedded %d inputs, want 6", embedder.inputs)
	}
	docs[0].Text = "olive preference"
	search(docs)
	if err := DropID(state, "first"); err != nil {
		t.Fatal(err)
	}
	db, err := openVectors(context.Background(), filepath.Join(state, "hot-cross-buns", "retrieval"))
	if err != nil {
		t.Fatal(err)
	}
	var rows int
	if err := db.QueryRow(`SELECT count(*) FROM entries WHERE doc = 'first'`).Scan(&rows); err != nil || rows != 0 {
		t.Fatalf("forgotten vector remains on disk: rows=%d err=%v", rows, err)
	}
	db.Close()
	if hits := search(docs); len(hits) != 0 {
		t.Fatalf("a stale caller reindexed a forgotten document: %#v", hits)
	}
	if hits := search(docs[1:]); len(hits) != 0 {
		t.Fatalf("removed document remains searchable: %#v", hits)
	}
}

func TestVectorStoreReplacesLegacyJSONIndexes(t *testing.T) {
	state := t.TempDir()
	root := filepath.Join(state, "hot-cross-buns", "retrieval")
	if err := os.MkdirAll(root, 0o700); err != nil {
		t.Fatal(err)
	}
	legacy := filepath.Join(root, indexName("test/one", "memory/global")+".json")
	if err := os.WriteFile(legacy, []byte(`{"version":1}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Search(context.Background(), state, "memory/global", "olive", []Document{{ID: "a", Text: "olive"}}, &countingEmbedder{}, 3); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(legacy); !os.IsNotExist(err) {
		t.Fatalf("the replaced JSON index should be removed, stat err=%v", err)
	}
	if got := decodeVector(encodeVector([]float32{1.5, -2, 0}), nil); len(got) != 3 || got[0] != 1.5 || got[1] != -2 {
		t.Fatalf("vector round trip: %v", got)
	}
}
