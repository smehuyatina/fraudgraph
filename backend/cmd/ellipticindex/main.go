package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"strconv"
	"syscall"

	"fraudgraph/internal/ellipticindex"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := run(ctx, os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(ctx context.Context, args []string) error {
	if len(args) == 0 {
		return errors.New("usage: ellipticindex build|lookup [flags]")
	}
	switch args[0] {
	case "build":
		flags := flag.NewFlagSet("build", flag.ContinueOnError)
		source := flags.String("archive", "", "ZIP with background_edges.csv")
		out := flags.String("out", "", "new destination directory")
		rows := flags.Int64("expected-rows", ellipticindex.OfficialRows, "required row count")
		if err := flags.Parse(args[1:]); err != nil {
			return err
		}
		if *source == "" || *out == "" || flags.NArg() != 0 {
			return errors.New("build requires --archive and --out")
		}
		manifest, err := ellipticindex.Build(ctx, *source, *out, *rows, func(stage string, rows int64) {
			fmt.Fprintf(os.Stderr, "%s: %d rows\n", stage, rows)
		})
		if err != nil {
			return err
		}
		return json.NewEncoder(os.Stdout).Encode(manifest)
	case "lookup":
		flags := flag.NewFlagSet("lookup", flag.ContinueOnError)
		path := flags.String("index", "", "index directory")
		cluster := flags.String("cluster", "", "unsigned cluster ID")
		direction := flags.String("direction", "outgoing", "outgoing or incoming")
		limit := flags.Int("limit", 100, "maximum edges in this page")
		offset := flags.Int64("offset", 0, "next_offset from a previous page")
		if err := flags.Parse(args[1:]); err != nil {
			return err
		}
		id, err := strconv.ParseUint(*cluster, 10, 64)
		if err != nil || *path == "" || flags.NArg() != 0 {
			return errors.New("lookup requires --index and a numeric --cluster")
		}
		index, err := ellipticindex.Open(*path)
		if err != nil {
			return err
		}
		defer index.Close()
		page, err := index.Lookup(id, ellipticindex.Direction(*direction), *offset, *limit)
		if err != nil {
			return err
		}
		return json.NewEncoder(os.Stdout).Encode(page)
	default:
		return fmt.Errorf("unknown subcommand %q", args[0])
	}
}
