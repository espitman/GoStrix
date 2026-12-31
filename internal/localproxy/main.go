// Command localproxy builds a private file-based Go module proxy for development.
// It packages only the library, CLI and embedded templates, never workspace data.
package main

import (
	"archive/zip"
	"fmt"
	"github.com/espitman/GoStrix/cli/generator"
	"golang.org/x/mod/module"
	"io/fs"
	"log"
	"os"
	"path/filepath"
	"strings"
	"time"
)

func must(e error) {
	if e != nil {
		log.Fatal(e)
	}
}
func main() {
	m, e := generator.ModuleFile()
	must(e)
	if m.Module.Mod.Path != generator.Library {
		log.Fatal("run from GoStrix root")
	}
	dir, e := os.MkdirTemp("", "gostrix-proxy-")
	must(e)
	name, e := module.EscapePath(generator.Library)
	must(e)
	base := filepath.Join(dir, name, "@v")
	must(os.MkdirAll(base, 0700))
	stamp := time.Now().UTC()
	v := fmt.Sprintf("v0.0.0-dev.%d", stamp.UnixNano())
	prefix := filepath.Join(base, v)
	mod, e := os.ReadFile("go.mod")
	must(e)
	must(os.WriteFile(prefix+".mod", mod, 0600))
	must(os.WriteFile(prefix+".info", []byte(fmt.Sprintf(`{"Version":%q,"Time":%q}`, v, stamp.Format(time.RFC3339))), 0600))
	must(os.WriteFile(filepath.Join(base, "list"), []byte(v+"\n"), 0600))
	f, e := os.Create(prefix + ".zip")
	must(e)
	z := zip.NewWriter(f)
	add := func(path string) error {
		b, e := os.ReadFile(path)
		if e != nil {
			return e
		}
		w, e := z.Create(generator.Library + "@" + v + "/" + filepath.ToSlash(path))
		if e != nil {
			return e
		}
		_, e = w.Write(b)
		return e
	}
	for _, p := range []string{"go.mod", "go.sum", "gostrix.go"} {
		must(add(p))
	}
	for _, p := range []string{"cli", "common", "module", "router", "templates", "testkit"} {
		must(filepath.WalkDir(p, func(path string, d fs.DirEntry, e error) error {
			if e != nil {
				return e
			}
			if d.IsDir() || !d.Type().IsRegular() || strings.HasSuffix(path, "_test.go") {
				return nil
			}
			switch filepath.Ext(path) {
			case ".go", ".tmpl", ".sql":
				return add(path)
			}
			return nil
		}))
	}
	must(z.Close())
	must(f.Close())
	fmt.Println(dir, v)
}
