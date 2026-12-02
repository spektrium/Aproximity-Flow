package main

import (
	"context"
	"fmt"
	"io"
	"time"

	"aproximity.dev/flow/internal/identity"
	"aproximity.dev/flow/internal/platform/config"
	"aproximity.dev/flow/internal/platform/db"
)

func recoverCommand(args []string, stdout, stderr io.Writer, environ []string) int {
	username := ""
	yes := false
	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "--yes":
			yes = true
		case "--username":
			if i+1 >= len(args) {
				fmt.Fprintln(stderr, "recover requires a value after --username")
				return 2
			}
			i++
			username = args[i]
		default:
			fmt.Fprintf(stderr, "unknown argument %q\n%s", args[i], helpText)
			return 2
		}
	}
	if username == "" || !yes {
		fmt.Fprintln(stderr, "recover replaces a password and requires --username and --yes")
		return 2
	}
	cfg, err := config.Load(environ)
	if err != nil {
		fmt.Fprintln(stderr, err.Error())
		return 1
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	pool, err := db.OpenPool(ctx, cfg.DatabaseURL)
	if err != nil {
		fmt.Fprintln(stderr, err.Error())
		return 1
	}
	defer pool.Close()
	accounts, err := identity.NewService(pool, cfg.BootstrapToken, cfg.SessionTTL, cfg.RememberTTL)
	if err != nil {
		fmt.Fprintln(stderr, err.Error())
		return 1
	}
	password, err := accounts.RecoverPassword(ctx, username)
	if err != nil {
		fmt.Fprintln(stderr, "recovery failed")
		return 1
	}
	fmt.Fprintln(stdout, password)
	return 0
}
