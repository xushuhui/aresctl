package cmd

import (
	"encoding/json"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

type OpenAPI struct {
	OpenAPI    string              `json:"openapi"`
	Info       Info                `json:"info"`
	Paths      map[string]PathItem `json:"paths"`
	Components Components          `json:"components"`
}

type Info struct {
	Title   string `json:"title"`
	Version string `json:"version"`
}

type PathItem struct {
	Get    *Operation `json:"get,omitempty"`
	Post   *Operation `json:"post,omitempty"`
	Put    *Operation `json:"put,omitempty"`
	Delete *Operation `json:"delete,omitempty"`
}

type Operation struct {
	Summary     string              `json:"summary,omitempty"`
	Tags        []string            `json:"tags,omitempty"`
	Parameters  []Parameter         `json:"parameters,omitempty"`
	RequestBody *RequestBody        `json:"requestBody,omitempty"`
	Responses   map[string]Response `json:"responses"`
}

type Parameter struct {
	Name        string `json:"name"`
	In          string `json:"in"`
	Required    bool   `json:"required"`
	Description string `json:"description,omitempty"`
	Schema      Schema `json:"schema"`
}

type RequestBody struct {
	Required bool                       `json:"required"`
	Content  map[string]MediaTypeObject `json:"content"`
}

type MediaTypeObject struct {
	Schema SchemaRef `json:"schema"`
}

type Response struct {
	Description string                     `json:"description"`
	Content     map[string]MediaTypeObject `json:"content,omitempty"`
}

type Schema struct {
	Type string `json:"type"`
}

type SchemaRef struct {
	Ref string `json:"$ref,omitempty"`
}

type Components struct {
	Schemas map[string]SchemaObject `json:"schemas"`
}

type SchemaObject struct {
	Type        string                 `json:"type"`
	Description string                 `json:"description,omitempty"`
	Properties  map[string]PropertyDef `json:"properties,omitempty"`
}

type PropertyDef struct {
	Type        string     `json:"type,omitempty"`
	Description string     `json:"description,omitempty"`
	Items       *SchemaRef `json:"items,omitempty"`
	Format      string     `json:"format,omitempty"`
	Ref         string     `json:"$ref,omitempty"`
}

type Route struct {
	Resource string
	Method   string
	Path     string
	Handler  string
	Comment  string
	Tag      string
}

func GenerateOpenAPI(routeDir, apiDir, outputFile string) error {
	var routes []Route
	err := walkGoFiles(routeDir, func(fset *token.FileSet, node *ast.File) {
		routes = append(routes, parseRoutes(fset, node)...)
	})
	if err != nil {
		return fmt.Errorf("parse routes: %w", err)
	}
	schemas, err := parseSchemas(apiDir)
	if err != nil {
		return fmt.Errorf("parse schemas: %w", err)
	}
	openapi := OpenAPI{
		OpenAPI: "3.0.0",
		Info: Info{
			Title:   "API Documentation",
			Version: "1.0.0",
		},
		Paths:      buildPaths(routes, schemas),
		Components: Components{Schemas: schemas},
	}

	data, err := json.MarshalIndent(openapi, "", "  ")
	if err != nil {
		return fmt.Errorf("encode OpenAPI: %w", err)
	}
	return os.WriteFile(outputFile, append(data, '\n'), 0o644)
}

func walkGoFiles(dir string, visit func(*token.FileSet, *ast.File)) error {
	return filepath.WalkDir(dir, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() || !strings.HasSuffix(path, ".go") {
			return nil
		}
		fset := token.NewFileSet()
		node, err := parser.ParseFile(fset, path, nil, parser.ParseComments)
		if err != nil {
			return err
		}
		visit(fset, node)
		return nil
	})
}

// SIMPLIFICATION: Only direct calls with literal paths are supported.
// Resolve identifiers if templates start using constants for route paths.
func routeCall(expr ast.Expr, groups map[string]string) (string, string, []ast.Expr) {
	call, ok := expr.(*ast.CallExpr)
	if !ok || len(call.Args) == 0 {
		return "", "", nil
	}
	sel, ok := call.Fun.(*ast.SelectorExpr)
	if !ok {
		return "", "", nil
	}
	lit, ok := call.Args[0].(*ast.BasicLit)
	if !ok || lit.Kind != token.STRING {
		return "", "", nil
	}
	path, err := strconv.Unquote(lit.Value)
	if err != nil {
		return "", "", nil
	}
	if receiver, ok := sel.X.(*ast.Ident); ok {
		path = groups[receiver.Name] + path
	}
	return sel.Sel.Name, path, call.Args[1:]
}

func parseRoutes(fset *token.FileSet, node *ast.File) []Route {
	var routes []Route
	for _, decl := range node.Decls {
		fn, ok := decl.(*ast.FuncDecl)
		if !ok || fn.Body == nil {
			continue
		}
		groups := map[string]string{}
		for _, stmt := range fn.Body.List {
			switch st := stmt.(type) {
			case *ast.AssignStmt:
				if len(st.Lhs) != 1 || len(st.Rhs) != 1 {
					continue
				}
				name, ok := st.Lhs[0].(*ast.Ident)
				if !ok {
					continue
				}
				method, path, _ := routeCall(st.Rhs[0], groups)
				if method == "Group" {
					groups[name.Name] = path
				} else {
					delete(groups, name.Name)
				}
			case *ast.ExprStmt:
				method, path, args := routeCall(st.X, groups)
				method = strings.ToUpper(method)
				if len(args) == 0 || (method != "GET" && method != "POST" && method != "PUT" && method != "DELETE") {
					continue
				}
				route := Route{Method: method, Path: path}
				if handler, ok := args[0].(*ast.SelectorExpr); ok {
					route.Handler = handler.Sel.Name
					if id, ok := handler.X.(*ast.Ident); ok {
						if base, ok := strings.CutSuffix(id.Name, "Handler"); ok && base != "" {
							route.Resource = capitalize(base)
						}
					}
				}
				for _, cg := range node.Comments {
					if fset.Position(cg.End()).Line == fset.Position(st.Pos()).Line-1 {
						summary, tag, _ := strings.Cut(cg.Text(), "@tag")
						route.Comment = strings.TrimSpace(summary)
						route.Tag = strings.TrimSpace(tag)
						break
					}
				}
				routes = append(routes, route)
			}
		}
	}
	return routes
}

func parseSchemas(dir string) (map[string]SchemaObject, error) {
	schemas := make(map[string]SchemaObject)
	err := walkGoFiles(dir, func(fset *token.FileSet, node *ast.File) {
		commentsByLine := make(map[int]string)
		for _, cg := range node.Comments {
			for _, comment := range cg.List {
				line := fset.Position(comment.Pos()).Line
				commentsByLine[line] = strings.TrimSpace(strings.TrimPrefix(comment.Text, "//"))
			}
		}

		ast.Inspect(node, func(n ast.Node) bool {
			typeSpec, ok := n.(*ast.TypeSpec)
			if !ok {
				return true
			}

			structType, ok := typeSpec.Type.(*ast.StructType)
			if !ok {
				return true
			}

			typeComment := ""

			if typeSpec.Doc != nil && len(typeSpec.Doc.List) > 0 {
				lastComment := typeSpec.Doc.List[len(typeSpec.Doc.List)-1]
				commentText := strings.TrimSpace(lastComment.Text)

				if strings.Contains(commentText, typeSpec.Name.Name) {
					parts := strings.SplitN(commentText, typeSpec.Name.Name, 2)
					if len(parts) == 2 && strings.TrimSpace(parts[1]) != "" {
						typeComment = strings.TrimSpace(parts[1])
					}
				} else {
					typeComment = commentText
				}
			} else {
				typePos := fset.Position(typeSpec.Pos())
				var bestComment *ast.CommentGroup
				minDistance := 3

				for _, cg := range node.Comments {
					commentEnd := fset.Position(cg.End())
					distance := typePos.Line - commentEnd.Line

					if distance > 0 && distance <= minDistance {
						commentText := cg.Text()
						if strings.Contains(commentText, typeSpec.Name.Name) {
							bestComment = cg
							minDistance = distance
						}
					}
				}

				if bestComment != nil {
					commentText := strings.TrimSpace(bestComment.Text())
					if strings.Contains(commentText, typeSpec.Name.Name) {
						parts := strings.SplitN(commentText, typeSpec.Name.Name, 2)
						if len(parts) == 2 && strings.TrimSpace(parts[1]) != "" {
							typeComment = strings.TrimSpace(parts[1])
						}
					}
				}
			}

			props := make(map[string]PropertyDef)
			for _, field := range structType.Fields.List {
				if len(field.Names) == 0 {
					continue
				}

				jsonTag := ""
				if field.Tag != nil {
					tag := strings.Trim(field.Tag.Value, "`")
					for _, part := range strings.Fields(tag) {
						if strings.HasPrefix(part, "json:") {
							jsonTag = strings.Trim(strings.TrimPrefix(part, "json:"), `"`)
							jsonTag = strings.Split(jsonTag, ",")[0]
						} else if strings.HasPrefix(part, "query:") {
							jsonTag = strings.Trim(strings.TrimPrefix(part, "query:"), `"`)
							jsonTag = strings.Split(jsonTag, ",")[0]
						}
					}
				}

				if jsonTag == "" || jsonTag == "-" {
					continue
				}

				prop := PropertyDef{}

				if field.Comment != nil {
					prop.Description = strings.TrimSpace(field.Comment.Text())
				} else {
					fieldLine := fset.Position(field.End()).Line
					if comment, ok := commentsByLine[fieldLine]; ok {
						prop.Description = comment
					}
				}

				switch t := field.Type.(type) {
				case *ast.Ident:
					prop.Type = mapGoType(t.Name)
					if t.Name == "int64" {
						prop.Format = "int64"
					}
				case *ast.StarExpr:
					if ident, ok := t.X.(*ast.Ident); ok {
						if isBasicType(ident.Name) {
							prop.Type = mapGoType(ident.Name)
							if ident.Name == "int64" {
								prop.Format = "int64"
							}
						} else {
							prop.Ref = "#/components/schemas/" + ident.Name
						}
					}
				case *ast.ArrayType:
					prop.Type = "array"
					if ident, ok := t.Elt.(*ast.Ident); ok {
						if ident.Name == "string" {
						} else {
							prop.Items = &SchemaRef{Ref: "#/components/schemas/" + ident.Name}
						}
					} else if starExpr, ok := t.Elt.(*ast.StarExpr); ok {
						if ident, ok := starExpr.X.(*ast.Ident); ok {
							prop.Items = &SchemaRef{Ref: "#/components/schemas/" + ident.Name}
						}
					}
				}

				props[jsonTag] = prop
			}

			if len(props) > 0 {
				schemas[typeSpec.Name.Name] = SchemaObject{
					Type:        "object",
					Description: typeComment,
					Properties:  props,
				}
			}
			return true
		})
	})
	if err != nil {
		return nil, err
	}
	if _, ok := schemas["ErrorResponse"]; !ok {
		schemas["ErrorResponse"] = SchemaObject{
			Type: "object",
			Properties: map[string]PropertyDef{
				"code":    {Type: "integer", Description: "错误码"},
				"message": {Type: "string", Description: "错误信息"},
			},
		}
	}
	return schemas, nil
}

func mapGoType(goType string) string {
	switch goType {
	case "string":
		return "string"
	case "int", "int32", "int64":
		return "integer"
	case "bool":
		return "boolean"
	default:
		return "string"
	}
}

func isBasicType(goType string) bool {
	switch goType {
	case "string", "int", "int32", "int64", "bool", "uint", "uint32", "uint64", "float32", "float64":
		return true
	default:
		return false
	}
}

func buildPaths(routes []Route, schemas map[string]SchemaObject) map[string]PathItem {
	paths := make(map[string]PathItem)

	for _, route := range routes {
		path := route.Path

		item := paths[path]
		op := buildOperation(route, schemas)

		switch route.Method {
		case "GET":
			item.Get = op
		case "POST":
			item.Post = op
		case "PUT":
			item.Put = op
		case "DELETE":
			item.Delete = op
		}

		paths[path] = item
	}

	return paths
}

func buildOperation(route Route, schemas map[string]SchemaObject) *Operation {
	op := &Operation{
		Summary: route.Comment,
		Responses: map[string]Response{
			"200": {Description: "Success"},
			"400": {Description: "Bad Request", Content: map[string]MediaTypeObject{
				"application/json": {Schema: SchemaRef{Ref: "#/components/schemas/ErrorResponse"}},
			}},
			"500": {Description: "Internal Error", Content: map[string]MediaTypeObject{
				"application/json": {Schema: SchemaRef{Ref: "#/components/schemas/ErrorResponse"}},
			}},
		},
	}

	if route.Comment == "" {
		op.Summary = route.Handler
	}

	if route.Tag != "" {
		op.Tags = []string{route.Tag}
	}

	if route.Method == "GET" {
		queryParams := getQueryParametersForHandler(route.Handler, schemas)
		op.Parameters = append(op.Parameters, queryParams...)
	}

	for _, part := range strings.Split(route.Path, "/") {
		if strings.HasPrefix(part, "{") && strings.HasSuffix(part, "}") {
			op.Parameters = append(op.Parameters, Parameter{Name: strings.Trim(part, "{}"), In: "path", Required: true, Schema: Schema{Type: "string"}})
		}
	}
	schemaName := func(suffix string) string {
		for _, name := range []string{route.Handler + suffix, route.Handler + route.Resource + suffix} {
			if _, ok := schemas[name]; ok {
				return name
			}
		}
		return ""
	}
	if requestSchema := schemaName("Request"); requestSchema != "" && (route.Method == "POST" || route.Method == "PUT") {
		op.RequestBody = &RequestBody{
			Required: true,
			Content: map[string]MediaTypeObject{
				"application/json": {Schema: SchemaRef{Ref: "#/components/schemas/" + requestSchema}},
			},
		}
	}

	responseSchema := schemaName("Response")
	if responseSchema == "" && route.Handler == "Get" && route.Resource != "" {
		if _, ok := schemas[route.Resource+"Response"]; ok {
			responseSchema = route.Resource + "Response"
		}
	}
	if responseSchema != "" {
		op.Responses["200"] = Response{
			Description: "Success",
			Content: map[string]MediaTypeObject{
				"application/json": {Schema: SchemaRef{Ref: "#/components/schemas/" + responseSchema}},
			},
		}
	}

	if route.Method == "GET" && strings.HasPrefix(route.Handler, "Get") {
		op.Responses["404"] = Response{Description: "Not Found", Content: map[string]MediaTypeObject{
			"application/json": {Schema: SchemaRef{Ref: "#/components/schemas/ErrorResponse"}},
		}}
	}

	return op
}

func getQueryParametersForHandler(handler string, schemas map[string]SchemaObject) []Parameter {
	requestStructName := handler + "Request"

	if schema, exists := schemas[requestStructName]; exists {
		var params []Parameter

		for propName, propDef := range schema.Properties {
			param := Parameter{
				Name:     propName,
				In:       "query",
				Required: false,
				Schema:   Schema{Type: propDef.Type},
			}

			if propDef.Description != "" {
				param.Description = propDef.Description
			}

			params = append(params, param)
		}

		return params
	}

	return []Parameter{}
}
