package cmd

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
)

const rootUsage = `Usage: aresctl <command> [arguments]

Aresctl is the CLI companion for the Ares Go web framework.

Commands:
  new <project-name>              Create a new Ares project
  generate <handler|crud> <name>  Generate handler or CRUD boilerplate
  openapi                         Generate OpenAPI specification
`

// Execute parses os.Args and runs the selected subcommand.
func Execute() error {
	return runArgs(os.Args[1:], os.Stdout)
}

func runArgs(args []string, out io.Writer) error {
	if len(args) == 0 {
		fmt.Fprint(out, rootUsage)
		return errors.New("expected a command: new, generate, or openapi")
	}

	switch args[0] {
	case "-h", "--help", "help":
		fmt.Fprint(out, rootUsage)
		return nil
	case "new":
		fs := flag.NewFlagSet("new", flag.ContinueOnError)
		fs.SetOutput(out)
		fs.Usage = func() {
			fmt.Fprintln(out, "Usage: aresctl new <project-name>")
		}
		if err := fs.Parse(args[1:]); err != nil {
			if errors.Is(err, flag.ErrHelp) {
				return nil
			}
			return err
		}
		if fs.NArg() != 1 {
			fs.Usage()
			return errors.New("new requires exactly 1 argument: <project-name>")
		}
		return (&NewCmd{ProjectName: fs.Arg(0)}).Run()
	case "generate":
		fs := flag.NewFlagSet("generate", flag.ContinueOnError)
		fs.SetOutput(out)
		fs.Usage = func() {
			fmt.Fprintln(out, "Usage: aresctl generate <handler|crud> <name>")
		}
		if err := fs.Parse(args[1:]); err != nil {
			if errors.Is(err, flag.ErrHelp) {
				return nil
			}
			return err
		}
		if fs.NArg() != 2 {
			fs.Usage()
			return errors.New("generate requires 2 arguments: <handler|crud> <name>")
		}
		return (&GenerateCmd{Type: fs.Arg(0), Name: fs.Arg(1)}).Run()
	case "openapi":
		fs := flag.NewFlagSet("openapi", flag.ContinueOnError)
		fs.SetOutput(out)
		fs.Usage = func() {
			fmt.Fprintln(out, "Usage: aresctl openapi")
		}
		if err := fs.Parse(args[1:]); err != nil {
			if errors.Is(err, flag.ErrHelp) {
				return nil
			}
			return err
		}
		if fs.NArg() != 0 {
			fs.Usage()
			return errors.New("openapi takes no arguments")
		}
		return (&OpenAPICmd{}).Run()
	default:
		fmt.Fprint(out, rootUsage)
		return fmt.Errorf("unknown command %q", args[0])
	}
}

type OpenAPICmd struct{}

func (c *OpenAPICmd) Run() error {
	if err := generateOpenAPI(); err != nil {
		return fmt.Errorf("generating OpenAPI: %w", err)
	}
	fmt.Println("✓ Generated openapi.yaml successfully")
	return nil
}

func generateOpenAPI() error {
	cwd, err := os.Getwd()
	if err != nil {
		return fmt.Errorf("failed to get current directory: %w", err)
	}

	routeDir := filepath.Join(cwd, "internal", "server")
	apiDir := filepath.Join(cwd, "api")
	outputFile := filepath.Join(cwd, "openapi.yaml")

	if _, err := os.Stat(routeDir); os.IsNotExist(err) {
		return fmt.Errorf("route directory not found: %s", routeDir)
	}
	if _, err := os.Stat(apiDir); os.IsNotExist(err) {
		return fmt.Errorf("api directory not found: %s", apiDir)
	}

	GenerateOpenAPI(routeDir, apiDir, outputFile)
	return nil
}
