package repo

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestPolicyAuditPipelineDirtyAndDistill(t *testing.T) {
	root := repoRoot(t)
	policyBin := filepath.Join(root, "bin/policy")
	auditBin := filepath.Join(root, "bin/audit")
	for _, b := range []string{policyBin, auditBin} {
		if _, err := os.Stat(b); err != nil {
			t.Fatalf("missing %s: run build.sh (%v)", b, err)
		}
	}

	t.Run("policy", func(t *testing.T) {
		tmp := t.TempDir()
		chunkDir := filepath.Join(tmp, "corpus", "policies")
		if err := os.MkdirAll(chunkDir, 0o755); err != nil {
			t.Fatal(err)
		}
		seedSrc := filepath.Join(root, "shared/kdb/policy/corpus/policies/chunk-0000.json")
		raw, err := os.ReadFile(seedSrc)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(chunkDir, "chunk-0000.json"), raw, 0o644); err != nil {
			t.Fatal(err)
		}

		run := func(args ...string) []byte {
			t.Helper()
			cmd := exec.Command(policyBin, args...)
			out, err := cmd.CombinedOutput()
			if err != nil {
				t.Fatalf("%v: %v\n%s", args, err, out)
			}
			return out
		}
		run("upsert", "--category", "vapid_env", "--path-glob", "tmp/vapid.env",
			"--action", "auto_copy", "--reason", "pipeline-test", "--root", tmp)
		st := decodeOK(t, run("status", "--root", tmp))
		if st["dirty"] != true {
			t.Fatalf("want dirty: %v", st)
		}
		run("distill", "--root", tmp)
		run("pack", "--root", tmp)
		st = decodeOK(t, run("status", "--root", tmp))
		if st["dirty"] != false {
			t.Fatalf("want clean: %v", st)
		}
		man, err := os.ReadFile(filepath.Join(tmp, "corpus", "manifest.json"))
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(man), "placeholder") {
			t.Fatalf("manifest placeholder: %s", man)
		}
	})

	t.Run("audit", func(t *testing.T) {
		tmp := t.TempDir()
		run := func(args ...string) []byte {
			t.Helper()
			cmd := exec.Command(auditBin, args...)
			out, err := cmd.CombinedOutput()
			if err != nil {
				t.Fatalf("%v: %v\n%s", args, err, out)
			}
			return out
		}
		run("append", "--branch", "feat-x", "--path", "tmp/vapid.env",
			"--category", "vapid_env", "--decision", "skip", "--root", tmp)
		st := decodeOK(t, run("status", "--root", tmp))
		if st["dirty"] != true {
			t.Fatalf("want dirty: %v", st)
		}
		run("distill", "--root", tmp)
		run("pack", "--root", tmp)
		st = decodeOK(t, run("status", "--root", tmp))
		if st["dirty"] != false {
			t.Fatalf("want clean: %v", st)
		}
	})
}

func TestPolicyAuditPipelineStatusDirtyVisibleToKdbTrack(t *testing.T) {
	if _, err := exec.LookPath("tt"); err != nil {
		t.Fatalf("tt required for this repo test: %v", err)
	}
	root := repoRoot(t)
	policyBin := filepath.Join(root, "bin/policy")
	tmp := t.TempDir()
	chunkDir := filepath.Join(tmp, "corpus", "policies")
	if err := os.MkdirAll(chunkDir, 0o755); err != nil {
		t.Fatal(err)
	}
	seed, err := os.ReadFile(filepath.Join(root, "shared/kdb/policy/corpus/policies/chunk-0000.json"))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(chunkDir, "chunk-0000.json"), seed, 0o644); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(policyBin, "upsert", "--category", "vapid_env", "--path-glob", "tmp/vapid.env",
		"--action", "auto_copy", "--reason", "kdb-track", "--root", tmp)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("upsert: %v\n%s", err, out)
	}

	reg := filepath.Join(tmp, "registry.yaml")
	regBody := "version: 1\nkdbs:\n  - id: policy\n    module_path: shared/kdb/policy\n    corpus_path: shared/kdb/policy/corpus\n" +
		"    status_cmd: \"" + policyBin + " status --root " + tmp + "\"\n" +
		"    distill_cmd: \"true\"\n    dump_cmd: \"true\"\n    merge_cmd: \"true\"\n    pack_cmd: \"true\"\n"
	if err := os.WriteFile(reg, []byte(regBody), 0o644); err != nil {
		t.Fatal(err)
	}
	out, err := exec.Command("tt", "kdb-track", "status-all", "--registry", reg).CombinedOutput()
	if err != nil {
		t.Fatalf("kdb-track: %v\n%s", err, out)
	}
	var resp struct {
		Statuses []struct {
			ID    string `json:"id"`
			Dirty bool   `json:"dirty"`
		} `json:"statuses"`
	}
	if err := json.Unmarshal(out, &resp); err != nil {
		t.Fatalf("json: %v\n%s", err, out)
	}
	found := false
	for _, st := range resp.Statuses {
		if st.ID == "policy" {
			found = true
			if !st.Dirty {
				t.Fatalf("policy not dirty: %s", out)
			}
		}
	}
	if !found {
		t.Fatalf("policy missing: %s", out)
	}
}

func decodeOK(t *testing.T, raw []byte) map[string]any {
	t.Helper()
	var m map[string]any
	if err := json.Unmarshal(raw, &m); err != nil {
		t.Fatalf("json: %v\n%s", err, raw)
	}
	if m["ok"] != true {
		t.Fatalf("ok!=true: %s", raw)
	}
	return m
}
