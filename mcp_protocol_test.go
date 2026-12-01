package main

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
)

func TestMCPInitializationAndInvalidMessages(t *testing.T) {
	const validParams = `{"protocolVersion":"2099-01-01","capabilities":{},"clientInfo":{"name":"test","version":"1"}}`
	const initialize = `{"jsonrpc":"2.0","id":3,"method":"initialize","params":` + validParams + `}`
	input := strings.Join([]string{
		`{broken`,
		`[]`,
		`{"jsonrpc":"2.0","id":null,"method":"ping"}`,
		`{"jsonrpc":"2.0","id":1,"method":"initialize"}`,
		`{"jsonrpc":"2.0","method":"notifications/initialized"}`,
		`{"jsonrpc":"2.0","id":2,"method":"tools/list"}`,
		initialize,
		`{"jsonrpc":"2.0","id":4,"method":"tools/list"}`,
		`{"jsonrpc":"2.0","id":5,"method":"ping"}`,
		`{"jsonrpc":"2.0","method":"notifications/initialized","params":null}`,
		`{"jsonrpc":"2.0","id":6,"method":"tools/list"}`,
		`{"jsonrpc":"2.0","method":"notifications/initialized"}`,
		`{"jsonrpc":"2.0","id":7,"method":"tools/list"}`,
		initialize,
	}, "\n")
	var out bytes.Buffer
	if err := serveMCP(strings.NewReader(input), &out, &Index{}); err != nil {
		t.Fatal(err)
	}
	dec := json.NewDecoder(&out)
	for _, want := range []struct {
		id   string
		code int
	}{
		{"null", -32700}, {"null", -32600}, {"null", -32600}, {"1", -32602},
		{"2", -32002}, {"3", 0}, {"4", -32002}, {"5", 0}, {"6", -32002}, {"7", 0}, {"3", -32600},
	} {
		var reply struct {
			ID     json.RawMessage `json:"id"`
			Error  *rpcError       `json:"error"`
			Result json.RawMessage `json:"result"`
		}
		if err := dec.Decode(&reply); err != nil {
			t.Fatal(err)
		}
		if string(reply.ID) != want.id || (reply.Error != nil) != (want.code != 0) ||
			(reply.Error != nil && reply.Error.Code != want.code) {
			t.Fatalf("id=%s error=%+v result=%s, want %+v", reply.ID, reply.Error, reply.Result, want)
		}
		if want.id == "3" && want.code == 0 && !bytes.Contains(reply.Result, []byte(`"protocolVersion":"`+mcpVersion+`"`)) {
			t.Fatalf("wrong negotiated version: %s", reply.Result)
		}
	}
	if dec.More() {
		t.Fatal("unexpected additional response")
	}
}

func TestMCPRejectsNullToolArguments(t *testing.T) {
	server := mcpServer{idx: &Index{}}
	for _, args := range []string{
		`{"query":"target","path":null}`,
		`{"query":"target","limit":null}`,
		`{"query":"target","mode":null}`,
		`{"query":"target","unexpected":true}`,
	} {
		if _, err := server.callTool("cadastre_search", json.RawMessage(args)); err == nil {
			t.Errorf("invalid arguments accepted: %s", args)
		}
	}
}
