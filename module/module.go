package module

import (
	"fmt"
	"go.uber.org/fx"
	"regexp"
)

type Definition struct {
	Name    string
	Options []fx.Option
}

var validName = regexp.MustCompile("^[a-zA-Z][a-zA-Z0-9_.-]*$")

type registration struct{}

// Register uses Fx's application-local namespace for uniqueness across independent option sets.
func Register(defs ...Definition) fx.Option {
	var opts []fx.Option
	for _, d := range defs {
		if !validName.MatchString(d.Name) {
			return fx.Error(fmt.Errorf("invalid module name"))
		}
		marker := fx.Annotate(func() registration { return registration{} }, fx.ResultTags(fmt.Sprintf("name:%q", d.Name)))
		opts = append(opts, fx.Provide(marker), fx.Module(d.Name, d.Options...))
	}
	return fx.Options(opts...)
}
