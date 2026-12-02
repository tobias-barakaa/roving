package library

import "testing"

func TestCleanFileName(t *testing.T) {
	cases := map[string]string{
		"notes.pdf":             "notes.pdf",
		`C:\docs\Chapter 1.pdf`: "Chapter 1.pdf",
		"../../etc/passwd":      "passwd",
		"":                      "document.pdf",
		"a\x00b\n.pdf":          "ab.pdf",
		"/":                     "document.pdf",
	}
	for in, want := range cases {
		if got := cleanFileName(in); got != want {
			t.Errorf("cleanFileName(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestCanManage(t *testing.T) {
	for _, r := range []string{"owner", "admin", "moderator"} {
		if !canManage(r) {
			t.Errorf("%s should manage", r)
		}
	}
	if canManage("member") || canManage("") {
		t.Error("members must not manage")
	}
}

func TestKinds(t *testing.T) {
	if !kinds["book"] || !kinds["paper"] || kinds["video"] || kinds[""] {
		t.Error("unexpected kinds table")
	}
}
