package gen

import (
	"bytes"
	"go/ast"
	"go/format"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLatestSpecGeneration(t *testing.T) {
	out := t.TempDir()
	if err := GenerateFromFile("../openapi/4.18.42/openapi.json", out); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"types_gen.go", "actions_gen.go", "client_gen.go"} {
		generated, err := os.ReadFile(filepath.Join(out, name))
		if err != nil {
			t.Fatal(err)
		}
		checkedIn, err := os.ReadFile(filepath.Join("../../api", name))
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(generated, checkedIn) {
			t.Fatalf("%s 生成物漂移，请运行 go generate ./...", name)
		}
		file, err := parser.ParseFile(token.NewFileSet(), name, generated, 0)
		if err != nil {
			t.Fatal(err)
		}
		if name == "actions_gen.go" {
			count := 0
			ast.Inspect(file, func(n ast.Node) bool {
				if spec, ok := n.(*ast.ValueSpec); ok {
					count += len(spec.Names)
				}
				return true
			})
			if count != 204 {
				t.Fatalf("action 数量 = %d", count)
			}
		}
		if name == "client_gen.go" {
			count := 0
			for _, decl := range file.Decls {
				if method, ok := decl.(*ast.FuncDecl); ok && method.Recv != nil {
					count++
				}
			}
			if count != 204 {
				t.Fatalf("生成方法数量 = %d", count)
			}
		}
		if name == "types_gen.go" && strings.Contains(string(generated), "GetMsgRequestMessageIDUnion") {
			t.Fatal("残留数值 ID Union")
		}
	}
}

func TestIDSchemaBoundaries(t *testing.T) {
	// 小规范只覆盖生成边界，调用真实生成器，不复写生成规则。
	spec := `{"openapi":"3.1.0","info":{"title":"test","version":"test"},"paths":{"/probe":{"post":{"requestBody":{"content":{"application/json":{"schema":{"type":"object","properties":{
	"message_id":{"anyOf":[{"type":"string"},{"type":"number"}]},
	"group_id":{"oneOf":[{"type":"integer"},{"type":"string"}]},
	"self_id":{"type":"integer"},
	"user_id":{"anyOf":[{"type":"string"},{"type":"null"}]},
	"sender_id":{"type":"string","nullable":true},
	"target_id":{"type":"array","items":{"type":"string"}},
	"operator_id":{"anyOf":[{"type":"boolean"},{"type":"string"}]},
	"data":{"type":"object","additionalProperties":true}}}}}}}}}}`
	dir := t.TempDir()
	path := filepath.Join(dir, "openapi.json")
	if err := os.WriteFile(path, []byte(spec), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := GenerateFromFile(path, dir); err != nil {
		t.Fatal(err)
	}
	file, err := parser.ParseFile(token.NewFileSet(), filepath.Join(dir, "types_gen.go"), nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	fields := map[string]string{}
	ast.Inspect(file, func(n ast.Node) bool {
		spec, ok := n.(*ast.TypeSpec)
		if !ok || spec.Name.Name != "ProbeRequest" {
			return true
		}
		for _, field := range spec.Type.(*ast.StructType).Fields.List {
			var name bytes.Buffer
			if err := format.Node(&name, token.NewFileSet(), field.Type); err != nil {
				t.Fatal(err)
			}
			fields[field.Names[0].Name] = name.String()
		}
		return false
	})
	for name, want := range map[string]string{
		"MessageID": "message.ID", "GroupID": "message.ID", "SelfID": "message.ID",
		"UserID": "*string", "SenderID": "*string", "TargetID": "[]string",
		"OperatorID": "*ProbeRequestOperatorIDUnion", "Data": "map[string]any",
	} {
		if fields[name] != want {
			t.Errorf("%s = %s，期望 %s", name, fields[name], want)
		}
	}
	unchanged, err := os.ReadFile(path)
	if err != nil || string(unchanged) != spec {
		t.Fatal("生成器修改了输入规范")
	}
}
