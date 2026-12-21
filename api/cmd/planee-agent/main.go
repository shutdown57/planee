package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"log"
	"os"
	"os/signal"
	"syscall"
	"time"

	"planee/api/internal/agentclient"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := run(ctx, os.Args[1:]); err != nil {
		log.Fatal(err)
	}
}

func run(ctx context.Context, args []string) error {
	if len(args) == 0 {
		return errors.New("usage: planee-agent configure|link|mcp")
	}
	store, err := agentclient.UserStore()
	if err != nil {
		return err
	}
	flags := flag.NewFlagSet(args[0], flag.ContinueOnError)
	profile := flags.String("profile", "default", "Local Planee credential profile")
	switch args[0] {
	case "configure":
		origin := flags.String("origin", "", "Planee HTTPS origin (HTTP on loopback for development)")
		fromStdin := flags.Bool("token-stdin", false, "Read an agent token from standard input")
		if err := flags.Parse(args[1:]); err != nil {
			return err
		}
		if *origin == "" || !*fromStdin || flags.NArg() != 0 {
			return errors.New("usage: planee-agent configure --profile NAME --origin URL --token-stdin")
		}
		token, err := io.ReadAll(io.LimitReader(os.Stdin, 1024))
		if err != nil {
			return err
		}
		if err := store.Configure(ctx, *profile, *origin, string(token)); err != nil {
			return err
		}
		fmt.Fprintf(os.Stderr, "Planee profile %q saved.\n", *profile)
		return nil
	case "link":
		if err := flags.Parse(args[1:]); err != nil {
			return err
		}
		if flags.NArg() != 1 {
			return errors.New("usage: planee-agent link --profile NAME PROJECT_URL")
		}
		saved, err := store.LoadProfile(*profile)
		if err != nil {
			return err
		}
		checkout, err := os.Getwd()
		if err != nil {
			return err
		}
		ctx, cancel := context.WithTimeout(ctx, 25*time.Second)
		defer cancel()
		if err := store.Link(ctx, agentclient.New(saved), checkout, flags.Arg(0)); err != nil {
			return err
		}
		fmt.Fprintln(os.Stderr, "Planee project linked to this repository.")
		return nil
	case "mcp":
		if err := flags.Parse(args[1:]); err != nil {
			return err
		}
		if flags.NArg() != 0 {
			return errors.New("usage: planee-agent mcp --profile NAME")
		}
		saved, err := store.LoadProfile(*profile)
		if err != nil {
			return err
		}
		server := agentclient.NewServer(store, agentclient.New(saved))
		return server.Run(ctx, &mcp.StdioTransport{})
	default:
		return errors.New("usage: planee-agent configure|link|mcp")
	}
}
