// Command admin performs the moderation actions that have no UI in phase 1.
//
//	admin promote   --email someone@example.com
//	admin suspend   --email someone@example.com
//	admin unsuspend --email someone@example.com
//
// Promote is how the first admin is created: there is no admin signup.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"time"

	"github.com/redis/go-redis/v9"

	"github.com/Centrine-O/lunestay/apps/backend/internal/admin"
	"github.com/Centrine-O/lunestay/apps/backend/internal/config"
	dbx "github.com/Centrine-O/lunestay/apps/backend/internal/db"
	"github.com/Centrine-O/lunestay/apps/backend/internal/db/sqlc"
	"github.com/Centrine-O/lunestay/apps/backend/internal/session"
)

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	if len(args) == 0 {
		return usage()
	}
	command, rest := args[0], args[1:]

	fs := flag.NewFlagSet(command, flag.ContinueOnError)
	email := fs.String("email", "", "the account's email address")
	if err := fs.Parse(rest); err != nil {
		return err
	}
	if *email == "" {
		return errors.New("--email is required")
	}

	cfg, err := config.Load(os.Getenv)
	if err != nil {
		return err
	}

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	pool, err := dbx.Connect(ctx, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer pool.Close()

	redisOpts, err := redis.ParseURL(cfg.RedisURL)
	if err != nil {
		return fmt.Errorf("parse REDIS_URL: %w", err)
	}
	rdb := redis.NewClient(redisOpts)
	defer func() { _ = rdb.Close() }()

	svc := admin.NewService(sqlc.New(pool), session.NewStore(rdb, time.Now))

	user, err := svc.FindByEmail(ctx, *email)
	if err != nil {
		if errors.Is(err, admin.ErrNotFound) {
			return fmt.Errorf("no account with the email %s", *email)
		}
		return err
	}

	switch command {
	case "promote":
		if err := svc.Promote(ctx, *email); err != nil {
			return err
		}
		fmt.Printf("%s is now an admin\n", user.Email)
	case "suspend":
		if err := svc.Suspend(ctx, user.ID); err != nil {
			return err
		}
		fmt.Printf("%s is suspended and signed out everywhere\n", user.Email)
	case "unsuspend":
		if err := svc.Unsuspend(ctx, user.ID); err != nil {
			return err
		}
		fmt.Printf("%s is active again\n", user.Email)
	default:
		return usage()
	}
	return nil
}

func usage() error {
	return errors.New("usage: admin promote|suspend|unsuspend --email someone@example.com")
}
