package cmd

import (
	"bytes"
	"strings"
	"testing"
)

func TestRewriteGoMod(t *testing.T) {
	in := `module ares-layout

go 1.27.0

require (
	github.com/go-sql-driver/mysql v1.7.1
	github.com/xushuhui/ares v0.0.0
)

replace github.com/xushuhui/ares => /Users/xsh/gp/ares
`
	got := string(rewriteGoMod([]byte(in), "my-service"))

	if !strings.HasPrefix(got, "module my-service\n") {
		t.Fatalf("expected updated module name, got:\n%s", got)
	}
	if strings.Contains(got, "replace github.com/xushuhui/ares => /Users/") {
		t.Fatalf("expected local replace directive to be stripped, got:\n%s", got)
	}
	if !strings.Contains(got, "github.com/go-sql-driver/mysql v1.7.1") {
		t.Fatalf("expected template dependencies to be preserved, got:\n%s", got)
	}
	if !strings.Contains(got, "go 1.27.0") {
		t.Fatalf("expected template Go version to be preserved, got:\n%s", got)
	}
}

func TestRunArgsHelpAndValidation(t *testing.T) {
	var buf bytes.Buffer
	if err := runArgs([]string{"--help"}, &buf); err != nil {
		t.Fatalf("--help returned unexpected error: %v", err)
	}
	if !strings.Contains(buf.String(), "Usage: aresctl") {
		t.Fatalf("expected usage output, got: %s", buf.String())
	}

	buf.Reset()
	if err := runArgs([]string{"unknown"}, &buf); err == nil {
		t.Fatal("expected error for unknown command")
	}

	buf.Reset()
	if err := runArgs([]string{"new"}, &buf); err == nil {
		t.Fatal("expected error when new is missing project name")
	}

	buf.Reset()
	if err := runArgs([]string{"generate", "handler"}, &buf); err == nil {
		t.Fatal("expected error when generate is missing name")
	}
}
