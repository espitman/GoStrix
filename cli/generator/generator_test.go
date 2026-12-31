package generator

import (
	"bytes"
	"os"
	"testing"
)

func TestGeneration(t *testing.T) {
	t.Chdir(t.TempDir())
	p, e := Project(Data{Name: "app", Module: "example.org/app", Version: "v0.1.0"})
	if e != nil {
		t.Fatal(e)
	}
	if e = p.Write(".", false); e != nil {
		t.Fatal(e)
	}
	gen := func(k, n string, o Options) error {
		p, e := Generate(k, n, o)
		if e != nil {
			return e
		}
		return p.Write(".", o.Dry)
	}
	if e = gen("module", "users", Options{}); e != nil {
		t.Fatal(e)
	}
	read := func(n string) []byte {
		b, e := os.ReadFile(n)
		if e != nil {
			t.Fatal(e)
		}
		return b
	}
	before := read("modules/users/module.go")
	for _, n := range []string{"ownership", "active-user"} {
		if e = gen("guard", "users/"+n, Options{}); e != nil {
			t.Fatal(e)
		}
	}
	if !bytes.Equal(before, read("modules/users/module.go")) {
		t.Fatal("module changed")
	}
	if e = gen("type", "users/user-role", Options{Dry: true}); e != nil {
		t.Fatal(e)
	}
	if _, e = os.Stat("modules/users/types"); !os.IsNotExist(e) {
		t.Fatal("dry run wrote files")
	}
	for _, x := range []struct {
		k, n string
		o    Options
	}{{"guard", "users/active_user", Options{}}, {"dto", "users/input", Options{}}, {"type", "users/../escape", Options{}}, {"type", "users/role", Options{Common: true}}, {"module", "users", Options{}}} {
		if gen(x.k, x.n, x.o) == nil {
			t.Fatal(x)
		}
	}
	if e = os.Symlink(t.TempDir(), "common"); e != nil {
		t.Fatal(e)
	}
	if gen("type", "money", Options{Common: true}) == nil {
		t.Fatal("symlink")
	}
}
