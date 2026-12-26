package main

import "testing"

func TestLedgerSnapshotFrontmatterRoundTrip(t *testing.T) {
	const header = "--- \r\ncustom: [original, values]\r\ncreated: yesterday\r\n---\r\n"
	cfg := &Config{MemoryDir: t.TempDir()}
	old := LedgerEntry{Action: "delete", Snapshot: &LedgerSnapshot{Content: "old entry"}}
	current := LedgerEntry{
		Action:   "delete",
		Snapshot: snapshotOf(Memory{Content: "current entry"}, "\r\n"+header+"\r\ncurrent entry"),
	}
	for _, entry := range []LedgerEntry{old, current} {
		if err := appendLedger(cfg, entry); err != nil {
			t.Fatal(err)
		}
	}
	got, err := readLedger(cfg)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got[0].Snapshot == nil || got[1].Snapshot == nil {
		t.Fatalf("want two snapshots, got %+v", got)
	}
	if got[0].Snapshot.Frontmatter != "" || got[0].Snapshot.Content != "old entry" {
		t.Errorf("legacy snapshot changed: %+v", got[0].Snapshot)
	}
	if got[1].Snapshot.Frontmatter != header || got[1].Snapshot.Content != "current entry" {
		t.Errorf("snapshot did not preserve the header and body: %+v", got[1].Snapshot)
	}
}
