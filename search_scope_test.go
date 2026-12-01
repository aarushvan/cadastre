package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"reflect"
	"strings"
	"testing"
)

func TestSearchPathScope(t *testing.T) {
	idx := &Index{Files: make(map[string]fileRecord)}
	for _, path := range []string{"lib/top.go", "lib/sub/nested.go", "library/sibling.go", "main.go"} {
		sym := makeSymbol(path, "go", "target", "target", "function", 1, 1, []byte("func target() {}"), "", nil)
		idx.Files[path] = fileRecord{Symbols: []symbol{sym}}
	}
	idx.flatten()
	idx.buildGraph()
	idx.prepareSearch()
	for _, mode := range []string{"lexical", "hybrid", "graph"} {
		for _, tc := range []struct {
			path string
			want []string
		}{
			{"lib/", []string{"lib/sub/nested.go", "lib/top.go"}},
			{"lib/top.go", []string{"lib/top.go"}},
			{"missing", nil},
			{".", []string{"lib/sub/nested.go", "lib/top.go", "library/sibling.go", "main.go"}},
		} {
			hits, err := Search(idx, "target", SearchOptions{Mode: mode, Limit: 10, Path: tc.path})
			if err != nil {
				t.Fatal(err)
			}
			var got []string
			for _, hit := range hits {
				got = append(got, hit.Symbol.Path)
			}
			if !reflect.DeepEqual(got, tc.want) {
				t.Errorf("%s %q: paths = %v, want %v", mode, tc.path, got, tc.want)
			}
		}
	}
	for _, mode := range []string{"lexical", "hybrid", "graph"} {
		full, err := Search(idx, "target", SearchOptions{Mode: mode, Limit: 100})
		if err != nil || len(full) != 4 {
			t.Fatalf("%s: full results = %+v (%v)", mode, full, err)
		}
		limited, err := Search(idx, "target", SearchOptions{Mode: mode, Limit: 1})
		if err != nil || !reflect.DeepEqual(limited, full[:1]) {
			t.Errorf("%s: limit=1 gave %+v (%v), want %+v", mode, limited, err, full[:1])
		}
	}
	for _, path := range []string{"../lib", "/lib", "lib/../library", "lib//nested"} {
		if _, err := Search(idx, "target", SearchOptions{Mode: "lexical", Limit: 1, Path: path}); err == nil {
			t.Errorf("invalid path %q accepted", path)
		}
	}
}

func TestScopedSearchCLIAndMCP(t *testing.T) {
	idx, _, filename := indexFixture(t)
	var out bytes.Buffer
	if err := run([]string{"query", "helper", "--path", "native.h", "--index", filename, "--json"},
		strings.NewReader(""), &out, io.Discard); err != nil {
		t.Fatal(err)
	}
	check := func(data []byte) {
		t.Helper()
		var hits []Hit
		if err := json.Unmarshal(data, &hits); err != nil || len(hits) != 1 || hits[0].Symbol.Path != "native.h" {
			t.Fatalf("scoped search returned %s (%v)", data, err)
		}
	}
	check(out.Bytes())
	server := mcpServer{idx: idx}
	result, err := server.callTool("cadastre_search", json.RawMessage(`{"query":"helper","path":"native.h"}`))
	if err != nil {
		t.Fatal(err)
	}
	data, err := json.Marshal(result)
	if err != nil {
		t.Fatal(err)
	}
	check(data)
}

func BenchmarkSearch(b *testing.B) {
	idx := &Index{Files: make(map[string]fileRecord)}
	for i := range 10000 {
		path := fmt.Sprintf("pkg%d/source.go", i%10)
		name := fmt.Sprintf("DecodeRequest%d", i)
		record := idx.Files[path]
		record.Symbols = append(record.Symbols, makeSymbol(path, "go", name, name, "function", i+1, i+1,
			[]byte("func "+name+"() { validate(payload) }"), "", nil))
		idx.Files[path] = record
	}
	idx.flatten()
	idx.buildGraph()
	idx.prepareSearch()
	for _, mode := range []string{"lexical", "hybrid", "graph"} {
		for _, scope := range []struct{ label, path string }{{"all", ""}, {"one-package", "pkg0"}} {
			b.Run(mode+"/"+scope.label, func(b *testing.B) {
				b.ReportAllocs()
				for i := 0; i < b.N; i++ {
					hits, err := Search(idx, "decode request", SearchOptions{Mode: mode, Limit: 10, Path: scope.path})
					if err != nil || len(hits) != 10 {
						b.Fatalf("hits = %d, err = %v", len(hits), err)
					}
				}
			})
		}
	}
}

func TestScopedSearchConcurrentReaders(t *testing.T) {
	idx, _, _ := indexFixture(t)
	for _, mode := range []string{"hybrid", "graph"} {
		t.Run(mode, func(t *testing.T) {
			t.Parallel()
			for range 32 {
				hits, err := Search(idx, "run", SearchOptions{Mode: mode, Limit: 1, Path: "lib"})
				if err != nil || len(hits) != 1 || hits[0].Symbol.Name != "Remote" || hits[0].Graph <= 0 {
					t.Fatalf("expected the scoped neighbor of an unscoped seed, got %+v (%v)", hits, err)
				}
				steps, err := TraceCallers(idx, "Remote", 1)
				if err != nil || len(steps) != 1 || steps[0].Symbol.Name != "run" {
					t.Fatalf("callers = %+v (%v)", steps, err)
				}
			}
		})
	}
}
