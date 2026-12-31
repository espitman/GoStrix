package config

import (
	"errors"
	"go.uber.org/fx"
	"net"
	"strconv"
)

type Config struct{ address string }

func (c Config) Address() string { return c.address }
func Load(values map[string]string) (Config, error) {
	a := "127.0.0.1:8080"
	for k, v := range values {
		if k != "ADDR" {
			return Config{}, errors.New("unknown configuration key")
		}
		a = v
	}
	host, p, e := net.SplitHostPort(a)
	n, err := strconv.Atoi(p)
	if e != nil || err != nil || strconv.Itoa(n) != p || n < 1 || n > 65535 || host != "localhost" && net.ParseIP(host) == nil {
		return Config{}, errors.New("invalid ADDR")
	}
	return Config{a}, nil
}
func Module(values map[string]string) fx.Option {
	c, e := Load(values)
	if e != nil {
		return fx.Error(e)
	}
	return fx.Supply(c)
}
