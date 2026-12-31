package generator

import (
	"errors"
	"fmt"
	"github.com/espitman/GoStrix/templates"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

func check(path string, replace bool) error {
	if !filepath.IsLocal(path) {
		return errors.New("unsafe path")
	}
	dir := "."
	for _, part := range strings.Split(path, "/") {
		entries, e := os.ReadDir(dir)
		if os.IsNotExist(e) {
			return nil
		}
		if e != nil {
			return e
		}
		for _, x := range entries {
			if strings.EqualFold(part, x.Name()) && (x.Name() != part || x.Type()&os.ModeSymlink != 0) {
				return fmt.Errorf("unsafe or ambiguous path: %s", path)
			}
		}
		dir = filepath.Join(dir, part)
	}
	if _, e := os.Lstat(path); !os.IsNotExist(e) && !replace {
		return fmt.Errorf("file exists: %s", path)
	}
	return nil
}
func (p Plan) Write(root string, dry bool) error {
	files := slices.Sorted(maps.Keys(p))
	reg := ""
	for _, f := range files {
		path := filepath.Join(root, f)
		_, existing := os.Lstat(path)
		replace := existing == nil && root == "." && strings.HasSuffix(f, "/registry_gen.go")
		if replace {
			reg = f
		}
		if e := check(path, replace); e != nil {
			return e
		}
		fmt.Println(path)
	}
	if dry {
		return nil
	}
	var created []string
	ok := false
	defer func() {
		if !ok {
			for _, path := range slices.Backward(created) {
				os.Remove(path)
			}
		}
	}()
	for _, f := range files {
		if f == reg {
			continue
		}
		path := filepath.Join(root, f)
		var dirs []string
		for d := filepath.Dir(path); d != "."; d = filepath.Dir(d) {
			if _, err := os.Lstat(d); !os.IsNotExist(err) {
				break
			}
			dirs = append(dirs, d)
		}
		for _, d := range slices.Backward(dirs) {
			if e := os.Mkdir(d, 0755); e != nil {
				return e
			}
			created = append(created, d)
		}
		out, e := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0644)
		if e != nil {
			return e
		}
		created = append(created, path)
		_, e = out.Write(p[f])
		ce := out.Close()
		if e != nil {
			return e
		}
		if ce != nil {
			return ce
		}
	}
	if reg != "" {
		tmp, e := os.CreateTemp(filepath.Dir(reg), ".registry-*")
		if e != nil {
			return e
		}
		defer os.Remove(tmp.Name())
		_, e = tmp.Write(p[reg])
		ce := tmp.Close()
		if e != nil {
			return e
		}
		if ce != nil {
			return ce
		}
		if e = os.Rename(tmp.Name(), reg); e != nil {
			return e
		}
	}
	ok = true
	return nil
}
func Project(d Data) (Plan, error) {
	p := Plan{}
	e := fs.WalkDir(templates.Files, "project", func(path string, x fs.DirEntry, e error) error {
		if e != nil || x.IsDir() {
			return e
		}
		dst := strings.TrimSuffix(strings.TrimPrefix(path, "project/"), ".tmpl")
		if dst == "env.example" || dst == "gitignore" {
			dst = "." + dst
		}
		return p.add(dst, strings.TrimSuffix(path, ".tmpl"), d)
	})
	if e != nil {
		return nil, e
	}
	p["modules/registry_gen.go"], e = registry("modules", d.Module, nil)
	return p, e
}
