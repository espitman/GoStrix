package database

import "go.uber.org/fx"

func Module(begin Begin) fx.Option { return fx.Module("database", fx.Supply(Unit{Begin: begin})) }
