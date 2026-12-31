package commands

import (
	"errors"
	"fmt"
	"github.com/espitman/GoStrix/cli/generator"
	"golang.org/x/mod/module"
	"golang.org/x/mod/semver"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"runtime/debug"
	"strings"
	"syscall"
)

var Version = "devel"

func version() string {
	if Version == "devel" {
		if b, ok := debug.ReadBuildInfo(); ok && semver.IsValid(b.Main.Version) && !module.IsPseudoVersion(b.Main.Version) && !strings.HasSuffix(b.Main.Version, "+dirty") {
			return b.Main.Version
		}
	}
	return Version
}
func run(dir string, args ...string) error {
	cmd := exec.Command("go", args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GOWORK=off")
	cmd.Stdin = os.Stdin
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	signals := make(chan os.Signal, 1)
	signal.Notify(signals, os.Interrupt, syscall.SIGTERM)
	defer signal.Stop(signals)
	if e := cmd.Start(); e != nil {
		return e
	}
	done := make(chan struct{})
	defer close(done)
	go func() {
		select {
		case s := <-signals:
			syscall.Kill(-cmd.Process.Pid, s.(syscall.Signal))
		case <-done:
		}
	}()
	return cmd.Wait()
}
func selected() string {
	m, e := generator.ModuleFile()
	if e == nil {
		for _, r := range m.Require {
			if r.Mod.Path == generator.Library {
				return r.Mod.Version
			}
		}
	}
	return ""
}
func verify(dir string) error {
	for _, a := range [][]string{{"mod", "tidy"}, {"build", "./..."}, {"test", "./..."}} {
		if e := run(dir, a...); e != nil {
			return e
		}
	}
	return nil
}
func newApp(args []string) error {
	d := generator.Data{Version: version()}
	dry := false
	if len(args) == 0 {
		return errors.New("missing project name")
	}
	d.Name = args[0]
	for i := 1; i < len(args); i++ {
		switch args[i] {
		case "--dry-run":
			dry = true
		case "--module", "--version":
			if i+1 == len(args) {
				return errors.New("missing flag value")
			}
			if args[i] == "--module" {
				d.Module = args[i+1]
			} else {
				d.Version = args[i+1]
			}
			i++
		default:
			return errors.New("unknown flag")
		}
	}
	if d.Module == "" {
		if st, err := os.Stdin.Stat(); err == nil && st.Mode()&os.ModeCharDevice != 0 {
			fmt.Print("Go module path: ")
			fmt.Scanln(&d.Module)
		}
	}
	if filepath.Base(d.Name) != d.Name || strings.HasPrefix(d.Name, ".") || module.CheckPath("example.org/"+d.Name) != nil || module.CheckPath(d.Module) != nil || d.Module == generator.Library {
		return errors.New("invalid project name or module path")
	}
	if !semver.IsValid(d.Version) || module.CanonicalVersion(d.Version) != d.Version || module.Check(generator.Library, d.Version) != nil {
		return errors.New("unreleased CLI: specify --version vX.Y.Z")
	}
	if _, e := os.Lstat(d.Name); !os.IsNotExist(e) {
		return errors.New("destination exists")
	}
	p, e := generator.Project(d)
	if e != nil {
		return e
	}
	if dry {
		return p.Write(d.Name, true)
	}
	tmp, e := os.MkdirTemp(".", ".gostrix-*")
	if e != nil {
		return e
	}
	defer os.RemoveAll(tmp)
	if e = p.Write(tmp, false); e != nil {
		return e
	}
	if e = verify(tmp); e != nil {
		return e
	}
	if _, e = os.Lstat(d.Name); !os.IsNotExist(e) {
		return errors.New("destination exists")
	}
	return os.Rename(tmp, d.Name)
}
func update(args []string) (err error) {
	old := selected()
	if old != "" && (len(args) == 0 || len(args) == 1 && args[0] == "--yes") {
		cmd := exec.Command("go", "list", "-m", "-versions", generator.Library)
		cmd.Env = append(os.Environ(), "GOWORK=off")
		b, e := cmd.Output()
		if e != nil {
			return e
		}
		latest := old
		for _, v := range strings.Fields(string(b)) {
			if semver.IsValid(v) && semver.Major(v) == semver.Major(old) && semver.Prerelease(v) == "" && semver.Compare(v, latest) > 0 {
				latest = v
			}
		}
		if latest == old {
			fmt.Println("already current", old)
			return nil
		}
		args = append([]string{latest}, args...)
	}
	if len(args) < 1 || !semver.IsValid(args[0]) || old == "" || semver.Major(old) != semver.Major(args[0]) || semver.Compare(args[0], old) <= 0 {
		return errors.New("specify a newer compatible version")
	}
	fmt.Println(old, "->", args[0])
	if len(args) != 2 || args[1] != "--yes" {
		return errors.New("confirm with --yes")
	}
	saved := map[string][]byte{}
	for _, f := range []string{"go.mod", "go.sum"} {
		info, e := os.Lstat(f)
		if os.IsNotExist(e) && f == "go.sum" {
			saved[f] = nil
			continue
		}
		if e != nil || !info.Mode().IsRegular() {
			return errors.New("invalid module files")
		}
		b, e := os.ReadFile(f)
		if e != nil {
			return e
		}
		saved[f] = b
	}
	defer func() {
		if err != nil {
			for f, b := range saved {
				if b == nil {
					if e := os.Remove(f); !os.IsNotExist(e) {
						err = errors.Join(err, e)
					}
				} else {
					err = errors.Join(err, os.WriteFile(f, b, 0644))
				}
			}
		}
	}()
	if err = run(".", "get", generator.Library+"@"+args[0]); err != nil {
		return err
	}
	if err = verify("."); err != nil {
		return err
	}
	if selected() != args[0] {
		return errors.New("unexpected resolved version")
	}
	return nil
}
func Execute(a []string) error {
	usage := errors.New("usage: gostrix new|generate|run|build|test|update|version")
	if len(a) == 0 {
		return usage
	}
	switch a[0] {
	case "help", "-h", "--help":
		fmt.Println(help)
		return nil
	case "new":
		return newApp(a[1:])
	case "generate":
		if len(a) < 3 {
			return usage
		}
		var o generator.Options
		for _, flag := range a[3:] {
			switch flag {
			case "--request":
				o.Request = true
			case "--response":
				o.Response = true
			case "--common":
				o.Common = true
			case "--dry-run":
				o.Dry = true
			default:
				return usage
			}
		}
		p, e := generator.Generate(a[1], a[2], o)
		if e != nil {
			return e
		}
		if e = p.Write(".", o.Dry); e == nil && !o.Dry && a[1] != "module" {
			fmt.Println("Wire the component explicitly in module.go or app.module.go")
		}
		return e
	case "version", "--version":
		lib := selected()
		if lib == "" {
			lib = "(outside project)"
		}
		fmt.Printf("CLI %s templates 1 library %s\n", version(), lib)
		return nil
	case "update":
		return update(a[1:])
	case "run":
		return run(".", "run", ".")
	case "test":
		args := []string{"test", "./..."}
		if len(a) > 1 {
			if a[1] != "--" {
				return usage
			}
			args = append(args, a[2:]...)
		}
		return run(".", args...)
	case "build":
		if e := run(".", "build", "."); e != nil {
			return e
		}
		m, e := generator.ModuleFile()
		if e == nil {
			fmt.Println(filepath.Base(m.Module.Mod.Path))
		}
		return e
	}
	return usage
}

const help = `GoStrix CLI

  gostrix new NAME --module PATH [--version vX.Y.Z] [--dry-run]
  gostrix generate module NAME
  gostrix generate KIND MODULE/NAME [--request | --response] [--dry-run]
  gostrix generate KIND NAME --common [--request | --response] [--dry-run]
  gostrix run
  gostrix build
  gostrix test [-- GO_TEST_ARGS...]
  gostrix update [VERSION] [--yes]
  gostrix version

Kinds: controller, service, repository, entity, type, dto, guard, interceptor,
pipe, filter, exception, event, listener, job, mapper, middleware.
DTOs require exactly one direction. Middleware requires --common.`
