package cmd

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestOpenAPIGeneration(t *testing.T) {
	dir := t.TempDir()
	write := func(name, src string) {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(src), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write("routes.go", `package server
 func external()
 func register(){
 api:=app.Group("/api")
 // Create user @tag Users
 api.POST("/users",userHandler.Create)
 }`)
	write("types.go", "package api\ntype CreateUserRequest struct {Name string `json:\"name\"`}")
	out := filepath.Join(dir, "openapi.json")
	if err := GenerateOpenAPI(dir, dir, out); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	var doc OpenAPI
	if err := json.Unmarshal(data, &doc); err != nil {
		t.Fatal(err)
	}
	post := doc.Paths["/api/users"].Post
	if post == nil || post.RequestBody == nil || post.RequestBody.Content["application/json"].Schema.Ref != "#/components/schemas/CreateUserRequest" {
		t.Fatalf("unexpected paths %v", doc.Paths)
	}
	if post.Summary != "Create user" || len(post.Tags) != 1 || post.Tags[0] != "Users" {
		t.Fatal("missing route annotation")
	}
	if post.Responses["200"].Content != nil {
		t.Fatal("reference to absent response")
	}
}

func TestOpenAPIErrors(t *testing.T) {
	good, bad := t.TempDir(), t.TempDir()
	if err := os.WriteFile(filepath.Join(bad, "invalid.go"), []byte("package"), 0o600); err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(good, "openapi.json")
	for _, tc := range []struct{ name, routes, api, file string }{
		{"routes", bad, good, out}, {"schemas", good, bad, out}, {"missing", filepath.Join(good, "missing"), good, out}, {"write", good, good, good},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if err := GenerateOpenAPI(tc.routes, tc.api, tc.file); err == nil {
				t.Fatal("expected error")
			}
		})
	}
}
