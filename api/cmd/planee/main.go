package main

import (
	"context"
	"database/sql"
	"errors"
	"flag"
	"fmt"
	"log"
	"os"
	"os/signal"
	"syscall"
	"time"

	"planee/api/internal/app"

	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"
)

func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}

func run() error {
	cfg, err := app.ConfigFromEnv()
	if err != nil {
		return err
	}
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	action := "serve"
	if len(os.Args) > 1 {
		action = os.Args[1]
	}
	switch action {
	case "migrate":
		migrations := os.Getenv("MIGRATIONS_DIR")
		if migrations == "" {
			migrations = "migrations"
		}
		database, err := sql.Open("pgx", cfg.DatabaseURL)
		if err != nil {
			return err
		}
		defer database.Close()
		if err := goose.SetDialect("postgres"); err != nil {
			return err
		}
		return goose.UpContext(ctx, database, migrations)
	case "bootstrap":
		flags := flag.NewFlagSet("bootstrap", flag.ContinueOnError)
		name := flags.String("workspace", "", "Workspace name")
		email := flags.String("owner", "", "Email address of the workspace owner")
		if err := flags.Parse(os.Args[2:]); err != nil {
			return err
		}
		server, err := app.Open(ctx, cfg, false)
		if err != nil {
			return err
		}
		defer server.Close()
		link, err := server.Bootstrap(ctx, *name, *email)
		if cfg.Development && link != "" {
			fmt.Println(link)
		}
		return err
	case "platform-admin":
		return platformAdmin(ctx, cfg, os.Args[2:])
	case "serve":
		server, err := app.Open(ctx, cfg, true)
		if err != nil {
			return err
		}
		defer server.Close()
		http := server.HTTP()
		listen := make(chan error, 1)
		go func() { listen <- http.Listen(cfg.Listen) }()
		select {
		case err := <-listen:
			return err
		case <-ctx.Done():
			shutdown, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			defer cancel()
			return http.ShutdownWithContext(shutdown)
		}
	default:
		return errors.New("available commands: serve, migrate, bootstrap, platform-admin")
	}
}

func platformAdmin(ctx context.Context, cfg app.Config, args []string) error {
	if len(args) == 0 || (args[0] != "grant" && args[0] != "revoke") {
		return errors.New("usage: planee platform-admin grant|revoke --email address")
	}
	flags := flag.NewFlagSet("platform-admin "+args[0], flag.ContinueOnError)
	email := flags.String("email", "", "Verified account email address")
	if err := flags.Parse(args[1:]); err != nil {
		return err
	}
	if *email == "" || flags.NArg() != 0 {
		return errors.New("usage: planee platform-admin grant|revoke --email address")
	}
	server, err := app.Open(ctx, cfg, false)
	if err != nil {
		return err
	}
	defer server.Close()
	modified, err := server.SetPlatformAdmin(ctx, *email, args[0] == "grant")
	if err != nil {
		return err
	}
	switch {
	case !modified:
		fmt.Println("Platform Admin access already matches the requested state.")
	case args[0] == "grant":
		fmt.Println("Platform Admin access granted.")
	default:
		fmt.Println("Platform Admin access revoked.")
	}
	return nil
}
