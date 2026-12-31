package websocket

import (
	"github.com/espitman/GoStrix/module/lifecycle"
	"go.uber.org/fx"
)

func Module(h *Server) fx.Option {
	return fx.Module("websocket", fx.Supply(h), fx.Invoke(func(l fx.Lifecycle, s *Server, opt lifecycle.Optional) {
		opt.Resolve().BeforeDrain(s.closeConnections)
		l.Append(fx.Hook{OnStop: s.Stop})
	}))
}
