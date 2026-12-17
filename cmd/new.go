package cmd

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

type NewCmd struct {
	ProjectName string
}

func (c *NewCmd) Run() error {
	if err := createNewProject(c.ProjectName); err != nil {
		return fmt.Errorf("creating project: %w", err)
	}
	fmt.Printf("✓ Successfully created project '%s'\n", c.ProjectName)
	fmt.Printf("\nNext steps:\n")
	fmt.Printf("  cd %s\n", c.ProjectName)
	fmt.Printf("  docker-compose -f deploy/docker-compose.yml up -d\n")
	fmt.Printf("  go run main.go\n")
	return nil
}

// rewriteGoMod updates the module path in a cloned ares-layout go.mod and
// strips any local replace directives pointing to a developer machine path.
func rewriteGoMod(content []byte, projectName string) []byte {
	lines := strings.Split(string(content), "\n")
	out := make([]string, 0, len(lines))
	replacedModule := false
	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		if !replacedModule && strings.HasPrefix(trimmed, "module ") {
			out = append(out, "module "+projectName)
			replacedModule = true
			continue
		}
		if strings.HasPrefix(trimmed, "replace ") && strings.Contains(trimmed, "=> /") {
			continue
		}
		out = append(out, line)
	}
	return []byte(strings.TrimRight(strings.Join(out, "\n"), "\n") + "\n")
}

func createNewProject(projectName string) error {
	// Check if directory already exists
	if _, err := os.Stat(projectName); !os.IsNotExist(err) {
		return fmt.Errorf("directory '%s' already exists", projectName)
	}

	// Clone ares-layout repository
	fmt.Printf("Cloning ares-layout template...\n")
	cmd := exec.Command("git", "clone", "https://github.com/xushuhui/ares-layout.git", projectName)
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("failed to clone template: %w", err)
	}

	// Remove .git directory
	gitDir := filepath.Join(projectName, ".git")
	if err := os.RemoveAll(gitDir); err != nil {
		return fmt.Errorf("failed to remove .git directory: %w", err)
	}

	// Update go.mod with new module name while preserving template dependencies
	goModPath := filepath.Join(projectName, "go.mod")
	content, err := os.ReadFile(goModPath)
	if err != nil {
		return fmt.Errorf("failed to read go.mod: %w", err)
	}

	newContent := rewriteGoMod(content, projectName)
	if err := os.WriteFile(goModPath, newContent, 0644); err != nil {
		return fmt.Errorf("failed to update go.mod: %w", err)
	}

	// Initialize new git repository
	cmd = exec.Command("git", "init")
	cmd.Dir = projectName
	if err := cmd.Run(); err != nil {
		// Not critical, just warn
		fmt.Printf("Warning: failed to initialize git repository\n")
	}

	return nil
}
