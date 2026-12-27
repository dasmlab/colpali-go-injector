package mcp

import (
	"bytes"
	"context"
	"strings"
	"testing"
)

func TestToolsListDoesNotNeedTheIndex(t *testing.T) {
	req := `{"jsonrpc":"2.0","id":1,"method":"tools/list"}`
	var in bytes.Buffer
	in.WriteString("Content-Length: ")
	in.WriteString(itoa(len(req)))
	in.WriteString("\r\n\r\n")
	in.WriteString(req)
	var out bytes.Buffer
	if err := Serve(context.Background(), &in, &out, nil); err != nil {
		t.Fatal(err)
	}
	got := out.String()
	if !strings.Contains(got, `"name":"search"`) && !strings.Contains(got, `"name": "search"`) {
		t.Fatalf("tools/list missing search: %s", got)
	}
}

func TestInitializeNamesTheServer(t *testing.T) {
	req := `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{}}`
	var in bytes.Buffer
	in.WriteString("Content-Length: ")
	in.WriteString(itoa(len(req)))
	in.WriteString("\r\n\r\n")
	in.WriteString(req)
	var out bytes.Buffer
	if err := Serve(context.Background(), &in, &out, nil); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "colpali-mcp") {
		t.Fatalf("initialize: %s", out.String())
	}
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var digits []byte
	for n > 0 {
		digits = append([]byte{byte('0' + n%10)}, digits...)
		n /= 10
	}
	return string(digits)
}
