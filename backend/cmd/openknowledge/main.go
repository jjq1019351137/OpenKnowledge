package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"syscall"
	"text/tabwriter"
	"time"

	"github.com/openknowledge/openknowledge/internal/app"
	"github.com/openknowledge/openknowledge/internal/backup"
	"github.com/openknowledge/openknowledge/internal/config"
	"github.com/openknowledge/openknowledge/internal/server"
)

func main() {
	if len(os.Args) < 2 {
		printUsage()
		os.Exit(2)
	}
	cfg, err := config.Load()
	if err != nil {
		fatal(err)
	}

	switch os.Args[1] {
	case "serve":
		cmdServe(cfg, os.Args[2:])
	case "migrate":
		cmdMigrate(cfg)
	case "key":
		cmdKey(cfg, os.Args[2:])
	case "backup":
		cmdBackup(cfg, os.Args[2:])
	case "version":
		fmt.Println(app.Version)
	case "help", "-h", "--help":
		printUsage()
	default:
		fmt.Fprintf(os.Stderr, "unknown command: %s\n", os.Args[1])
		printUsage()
		os.Exit(2)
	}
}

func printUsage() {
	fmt.Fprintf(os.Stderr, `OpenKnowledge server CLI (%s)

Usage:
  openknowledge serve
  openknowledge migrate
  openknowledge key create [--device NAME] [--platform PLATFORM]
  openknowledge key list
  openknowledge key revoke <key-id>
  openknowledge key rotate <key-id>
  openknowledge backup create
  openknowledge backup list
  openknowledge backup verify [backup-id]
  openknowledge version

Environment:
  OK_HOST, OK_PORT, OK_DATA_DIR, OK_BUSY_TIMEOUT_MS, OK_BACKUP_RETAIN, OK_STATIC_DIR
`, app.Version)
}

func cmdServe(cfg config.Config, args []string) {
	fs := flag.NewFlagSet("serve", flag.ExitOnError)
	_ = fs.Parse(args)

	sqlDB, err := app.Bootstrap(cfg)
	if err != nil {
		fatal(err)
	}
	defer sqlDB.Close()

	srv := server.New(cfg, sqlDB, app.Version)
	go func() {
		fmt.Printf("OpenKnowledge listening on http://%s\n", cfg.Addr())
		fmt.Printf("data dir: %s\n", cfg.DataDir)
		if err := srv.ListenAndServe(); err != nil && err.Error() != "http: Server closed" {
			fatal(err)
		}
	}()

	ch := make(chan os.Signal, 1)
	signal.Notify(ch, syscall.SIGINT, syscall.SIGTERM)
	<-ch
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	_ = srv.Shutdown(ctx)
}

func cmdMigrate(cfg config.Config) {
	sqlDB, err := app.Bootstrap(cfg)
	if err != nil {
		fatal(err)
	}
	defer sqlDB.Close()
	fmt.Println("migrations applied")
}

func cmdKey(cfg config.Config, args []string) {
	if len(args) < 1 {
		fatal(fmt.Errorf("key subcommand required"))
	}
	sqlDB, err := app.Bootstrap(cfg)
	if err != nil {
		fatal(err)
	}
	defer sqlDB.Close()
	store := app.DeviceStore(sqlDB)
	ctx := context.Background()

	switch args[0] {
	case "create":
		fs := flag.NewFlagSet("key create", flag.ExitOnError)
		name := fs.String("device", "unnamed-device", "device name")
		platform := fs.String("platform", "unknown", "platform: windows|linux|macos|web|unknown")
		_ = fs.Parse(args[1:])
		res, err := store.Create(ctx, *name, *platform)
		if err != nil {
			fatal(err)
		}
		fmt.Println("Device created. Store this API key now; it will not be shown again.")
		fmt.Printf("device_id:  %s\n", res.Device.ID)
		fmt.Printf("key_id:     %s\n", res.Key.ID)
		fmt.Printf("key_prefix: %s\n", res.Key.KeyPrefix)
		fmt.Printf("api_key:    %s\n", res.Plaintext)

	case "list":
		keys, err := store.ListKeys(ctx)
		if err != nil {
			fatal(err)
		}
		devs, err := store.ListDevices(ctx)
		if err != nil {
			fatal(err)
		}
		nameByID := map[string]string{}
		for _, d := range devs {
			nameByID[d.ID] = d.Name
		}
		tw := tabwriter.NewWriter(os.Stdout, 0, 4, 2, ' ', 0)
		fmt.Fprintln(tw, "KEY_ID\tDEVICE\tPREFIX\tSTATUS\tCREATED")
		for _, k := range keys {
			fmt.Fprintf(tw, "%s\t%s\t%s\t%s\t%s\n",
				k.ID, nameByID[k.DeviceID], k.KeyPrefix, k.Status, k.CreatedAt)
		}
		_ = tw.Flush()

	case "revoke":
		if len(args) < 2 {
			fatal(fmt.Errorf("usage: key revoke <key-id>"))
		}
		if err := store.RevokeKey(ctx, args[1]); err != nil {
			fatal(err)
		}
		fmt.Println("revoked")

	case "rotate":
		if len(args) < 2 {
			fatal(fmt.Errorf("usage: key rotate <key-id>"))
		}
		res, err := store.RotateKey(ctx, args[1])
		if err != nil {
			fatal(err)
		}
		fmt.Println("Key rotated. Store the new API key now; it will not be shown again.")
		fmt.Printf("device_id:  %s\n", res.Device.ID)
		fmt.Printf("key_id:     %s\n", res.Key.ID)
		fmt.Printf("key_prefix: %s\n", res.Key.KeyPrefix)
		fmt.Printf("api_key:    %s\n", res.Plaintext)

	default:
		fatal(fmt.Errorf("unknown key subcommand: %s", args[0]))
	}
}

func cmdBackup(cfg config.Config, args []string) {
	if len(args) < 1 {
		fatal(fmt.Errorf("backup subcommand required"))
	}
	sqlDB, err := app.Bootstrap(cfg)
	if err != nil {
		fatal(err)
	}
	defer sqlDB.Close()
	svc := backup.NewService(cfg, sqlDB)
	ctx := context.Background()

	switch args[0] {
	case "create":
		info, err := svc.Create(ctx)
		if err != nil {
			fatal(err)
		}
		fmt.Printf("backup_id: %s\npath: %s\n", info.ID, info.Path)
	case "list":
		items, err := svc.List()
		if err != nil {
			fatal(err)
		}
		for _, it := range items {
			fmt.Printf("%s\t%s\t%s\n", it.ID, it.CreatedAt, it.Path)
		}
	case "verify":
		id := ""
		if len(args) > 1 {
			id = args[1]
		}
		res, err := svc.Verify(ctx, id)
		if err != nil {
			fatal(err)
		}
		fmt.Printf("ok=%v integrity=%s message=%s\n", res.OK, res.Integrity, res.Message)
	default:
		fatal(fmt.Errorf("unknown backup subcommand: %s", args[0]))
	}
}

func fatal(err error) {
	fmt.Fprintf(os.Stderr, "error: %v\n", err)
	os.Exit(1)
}
