package main

import (
	"errors"
	"fmt"
	"github.com/espitman/GoStrix/cli/commands"
	"os"
	"os/exec"
)

func main() {
	if e := commands.Execute(os.Args[1:]); e != nil {
		fmt.Fprintln(os.Stderr, e)
		var x *exec.ExitError
		if errors.As(e, &x) && x.ExitCode() > 0 {
			os.Exit(x.ExitCode())
		}
		os.Exit(1)
	}
}
