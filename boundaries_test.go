package gostrix_test

import (
	"encoding/json"
	"os/exec"
	"strings"
	"testing"
)

// Inspect production imports, including dependencies reached through intermediate packages.
func TestK01K02PackageBoundaries(t *testing.T) {
	const root = "github.com/espitman/GoStrix"
	cmd := exec.Command("go", "list", "-json=ImportPath,Imports,Deps,Module", "./...")
	data, err := cmd.Output()
	if err != nil {
		t.Fatal(err)
	}
	d := json.NewDecoder(strings.NewReader(string(data)))
	count := 0
	for d.More() {
		var p struct {
			ImportPath    string
			Imports, Deps []string
			Module        struct{ Path string }
		}
		if err = d.Decode(&p); err != nil {
			t.Fatal(err)
		}
		if p.Module.Path != root {
			t.Fatalf("unexpected module %s", p.Module.Path)
		}
		name := strings.TrimPrefix(p.ImportPath, root)
		runtime := name == "" || strings.HasPrefix(name, "/module") || strings.HasPrefix(name, "/router") || strings.HasPrefix(name, "/common")
		domain := strings.HasSuffix(name, "/types") || strings.HasSuffix(name, "/entities") || strings.HasSuffix(name, "/services")
		for _, dep := range p.Deps {
			if dep == root+"/testkit" {
				t.Errorf("%s depends on testkit", name)
			}
			if runtime && (strings.HasPrefix(dep, root+"/cli/") || strings.HasPrefix(dep, root+"/examples/") || dep == root+"/templates") {
				t.Errorf("runtime %s depends on %s", name, dep)
			}
			if domain && (dep == "net/http" || strings.Contains(dep, "/dto/") || dep == root+"/router" || dep == "go.uber.org/fx" || strings.HasPrefix(dep, "github.com/jackc/pgx")) {
				t.Errorf("domain %s depends on %s", name, dep)
			}
		}
		for _, dep := range p.Imports {
			if _, tail, ok := strings.Cut(dep, "/modules/"); ok {
				feature, private, _ := strings.Cut(tail, "/")
				if private != "" && !strings.Contains(name, "/modules/"+feature+"/") && !strings.HasSuffix(name, "/modules/"+feature) {
					t.Errorf("private import %s from %s", dep, name)
				}
			}
		}
		count++
	}
	if count == 0 {
		t.Fatal("empty package graph")
	}
}
