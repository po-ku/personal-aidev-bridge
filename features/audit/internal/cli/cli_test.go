package cli

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
)

func TestHelpAndAppendList(t *testing.T) {
	var out bytes.Buffer
	if code := Main([]string{"help"}, &out, &bytes.Buffer{}); code != 0 {
		t.Fatalf("help code=%d", code)
	}
	if !strings.Contains(out.String(), "Purpose") {
		t.Fatal("help missing Purpose")
	}
	root := t.TempDir()
	out.Reset()
	var errBuf bytes.Buffer
	code := Main([]string{
		"append", "--branch", "feat-x", "--path", "tmp/vapid.env",
		"--category", "vapid_env", "--decision", "copy", "--copied", "--root", root,
	}, &out, &errBuf)
	if code != 0 {
		t.Fatalf("append: %d %s", code, errBuf.String())
	}
	out.Reset()
	code = Main([]string{"list", "--branch", "feat-x", "--root", root}, &out, &errBuf)
	if code != 0 {
		t.Fatalf("list: %d %s", code, errBuf.String())
	}
	var resp struct {
		OK     bool            `json:"ok"`
		Events []map[string]any `json:"events"`
	}
	if err := json.Unmarshal(out.Bytes(), &resp); err != nil {
		t.Fatal(err)
	}
	if !resp.OK || len(resp.Events) != 1 {
		t.Fatalf("resp=%+v", resp)
	}
}
