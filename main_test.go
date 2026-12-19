package main

import (
	"strings"
	"testing"
)

func TestSplitStatements(t *testing.T) {
	sql := "create table a (x text); -- sha256(code); never stored\n" +
		"create table b (y text default 'a;b', z text default 'it''s');\n" +
		"/* done; */ create index i on b (y);"
	stmts := splitStatements(sql)
	if len(stmts) != 3 {
		t.Fatalf("got %d statements: %q", len(stmts), stmts)
	}
	for _, want := range []string{"create table a", "create table b", "create index"} {
		if !strings.Contains(stmts[0]+stmts[1]+stmts[2], want) {
			t.Errorf("missing %q in %q", want, stmts)
		}
	}
	if !strings.Contains(stmts[1], "'a;b'") || !strings.Contains(stmts[1], "'it''s'") {
		t.Errorf("string literals broken up: %q", stmts[1])
	}
	// The real migration file must split into whole statements.
	real := splitStatements(authMigration)
	for i, s := range real {
		trimmed := strings.TrimSpace(s)
		if trimmed == "" {
			continue
		}
		// Every chunk that starts a CREATE must also contain its closing paren
		// or be a complete index statement (guards the comment-semicolon regression).
		if strings.HasPrefix(trimmed, "create table") && !strings.Contains(trimmed, ")") {
			t.Errorf("statement %d looks truncated: %q", i, trimmed)
		}
	}
}
