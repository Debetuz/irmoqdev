//go:build !windows

package winsvc

import (
	"context"
	"io"
	"log"
)

func Install(name, display, exe string, args []string) error { return ErrUnsupported }
func Uninstall(name string) error                            { return ErrUnsupported }
func Start(name string) error                                { return ErrUnsupported }
func Stop(name string) error                                 { return ErrUnsupported }
func Status(name string) (string, error)                     { return "", ErrUnsupported }

// Run — Windows bo'lmagan tizimda oddiy ishga tushirish.
func Run(name string, fn func(ctx context.Context) int) int { return fn(context.Background()) }

func redirectLog(w io.Writer)                 { log.SetOutput(w) }
func addFirewallRule(name, port string) error { return ErrUnsupported }
func deleteFirewallRule(name string) error    { return ErrUnsupported }
