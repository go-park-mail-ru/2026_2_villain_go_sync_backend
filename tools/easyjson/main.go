package main

import (
	"fmt"
	"github.com/mailru/easyjson/bootstrap"
	ejparser "github.com/mailru/easyjson/parser"
	"go/ast"
	"go/format"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

func main() {
	var generators []*bootstrap.Generator
	roots := []string{"internal/dto", "internal/gateway/handlers", "internal/onlineconf/delivery", "internal/onlineconf/models", "pkg/onlineconf"}
	for _, root := range roots {
		err := filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") || strings.HasSuffix(path, "_easyjson.go") {
				return nil
			}
			f, err := parser.ParseFile(token.NewFileSet(), path, nil, 0)
			if err != nil {
				return err
			}
			var names []string
			for _, decl := range f.Decls {
				g, ok := decl.(*ast.GenDecl)
				if !ok {
					continue
				}
				for _, spec := range g.Specs {
					t, ok := spec.(*ast.TypeSpec)
					if !ok || t.TypeParams != nil {
						continue
					}
					s, ok := t.Type.(*ast.StructType)
					if !ok {
						continue
					}
					for _, field := range s.Fields.List {
						if len(field.Names) == 0 || (field.Tag != nil && strings.Contains(field.Tag.Value, "json:")) {
							names = append(names, t.Name.Name)
							break
						}
					}
				}
			}
			if len(names) == 0 {
				return nil
			}
			p := ejparser.Parser{}
			if err := p.Parse(path, false); err != nil {
				return err
			}
			strict := strings.Contains(path, "internal/onlineconf/") || strings.HasSuffix(path, "handlers/vacancy/request.go") || strings.HasSuffix(path, "handlers/application/application.go")
			generators = append(generators, &bootstrap.Generator{PkgPath: p.PkgPath, PkgName: p.PkgName, Types: names, OutName: strings.TrimSuffix(path, ".go") + "_easyjson.go", DisallowUnknownFields: strict, StubsOnly: true})
			return nil
		})
		if err != nil {
			panic(err)
		}
	}
	for _, g := range generators {
		if err := g.Run(); err != nil {
			panic(err)
		}
	}
	for _, g := range generators {
		g.StubsOnly = false
		fmt.Println(g.OutName)
		if err := g.Run(); err != nil {
			panic(err)
		}
		if err := fixNull(g.OutName); err != nil {
			panic(err)
		}
	}
}

func fixNull(path string) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	pattern := regexp.MustCompile(`if in.IsNull\(\) \{\s*in.Skip\(\)\s*\} else \{\s*if data := in.Raw\(\); in.Ok\(\) \{\s*in.AddError\(\(out\.([A-Za-z0-9_]+)\).UnmarshalJSON\(data\)\)`)
	data = pattern.ReplaceAll(data, []byte(`if in.IsNull() { in.AddError((out.$1).UnmarshalJSON([]byte("null"))); in.Skip() } else { if data := in.Raw(); in.Ok() { in.AddError((out.$1).UnmarshalJSON(data))`))
	data, err = format.Source(data)
	if err != nil {
		return err
	}
	return os.WriteFile(path, data, 0644)
}
