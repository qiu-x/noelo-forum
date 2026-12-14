package main

import (
	"context"
	"crypto/rand"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	_ "net/http/pprof"
	"os"
	"os/signal"
	"syscall"
	"time"

	"forumapp/forum"
	"forumapp/page"
	"forumapp/session"
	"forumapp/storage"

	"github.com/lmittmann/tint"
	"golang.org/x/net/netutil"
)

var errCommand = errors.New("use at most one of -init-db, -grant-admin NAME or -revoke-admin NAME")

func main() {
	logger := slog.New(tint.NewHandler(os.Stdout, nil))
	slog.SetDefault(logger)
	if err := run(logger); err != nil {
		logger.Error("forum stopped", slog.Any("error", err))
		os.Exit(1)
	}
}

func run(logger *slog.Logger) (err error) {
	host := flag.String("host", "0.0.0.0", "Application host IP")
	port := flag.String("port", "8080", "Application port")
	provision := flag.Bool("init-db", false, "Ensure database and views exist, then exit")
	grant := flag.String("grant-admin", "", "Allow an existing username to publish news, then exit")
	revoke := flag.String("revoke-admin", "", "Remove news publishing rights, then exit")
	flag.Parse()
	if flag.NArg() != 0 || *grant != "" && *revoke != "" ||
		*provision && (*grant != "" || *revoke != "") {
		return errCommand
	}
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGTERM, syscall.SIGINT)
	defer stop()
	dsn := os.Getenv("COUCHDB_DSN")
	if dsn == "" {
		dsn = "http://localhost:5984"
	}
	name := os.Getenv("COUCHDB_DB")
	if name == "" {
		name = "forum"
	}
	startup, cancel := context.WithTimeout(ctx, 20*time.Second)
	store, err := storage.ConnectCouchDB(startup, dsn, name,
		os.Getenv("COUCHDB_USER"), os.Getenv("COUCHDB_PASSWORD"), *provision)
	cancel()
	if err != nil {
		return fmt.Errorf("initialize CouchDB: %w", err)
	}
	defer func() { err = errors.Join(err, store.Close()) }()
	if *provision {
		logger.Info("database ready", slog.String("database", name))
		return nil
	}
	if *grant != "" {
		return store.SetAdmin(ctx, forum.NewUserID(*grant), true)
	}
	if *revoke != "" {
		return store.SetAdmin(ctx, forum.NewUserID(*revoke), false)
	}
	return serve(ctx, logger, store, net.JoinHostPort(*host, *port))
}

func serve(ctx context.Context, logger *slog.Logger, store *storage.Store, addr string) error {
	app := forum.New(store.With, time.Now, rand.Text)
	router := page.New(app, session.NewSessions(time.Now))
	srv := &http.Server{
		Addr: addr, Handler: LoggerMiddleware(logger, router),
		ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 10 * time.Second,
		WriteTimeout: 30 * time.Second, IdleTimeout: 60 * time.Second, MaxHeaderBytes: 32 << 10,
	}
	const maxConnections = 128
	var config net.ListenConfig
	listener, err := config.Listen(ctx, "tcp", srv.Addr)
	if err != nil {
		return err
	}
	stopped := make(chan error, 1)
	go func() { stopped <- srv.Serve(netutil.LimitListener(listener, maxConnections)) }()
	logger.Info("starting forum", slog.String("address", srv.Addr))
	select {
	case err := <-stopped:
		return err
	case <-ctx.Done():
		shutdown, cancel := context.WithTimeout(context.WithoutCancel(ctx), 15*time.Second)
		defer cancel()
		return srv.Shutdown(shutdown)
	}
}
