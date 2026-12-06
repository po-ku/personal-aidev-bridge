package main

import "testing"

func TestClassifyPath(t *testing.T) {
	t.Parallel()
	cases := []struct {
		in, cat, glob string
	}{
		{"tmp/vapid.env", "vapid_env", "tmp/vapid.env"},
		{"settings/push_subscriptions.yaml", "push_subscriptions", "settings/push_subscriptions.yaml"},
		{"settings/workspaces.yaml", "workspaces_yaml", "settings/workspaces.yaml"},
		{"shared/kdb/backlog/data/x.sqlite", "backlog_data", "shared/kdb/backlog/data/**"},
		{"tmp/foo.log", "other_local", "*"},
	}
	for _, tc := range cases {
		cat, glob := ClassifyPath(tc.in)
		if cat != tc.cat || glob != tc.glob {
			t.Fatalf("%s: got (%s,%s) want (%s,%s)", tc.in, cat, glob, tc.cat, tc.glob)
		}
	}
}
