// Command pqexplorer indexes a PQ-Chain archive node into SQLite and serves the
// explorer API and web UI from one binary.
package main

import (
	"context"
	"errors"
	"flag"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/wanchain/pure-pq-explorer/api"
	"github.com/wanchain/pure-pq-explorer/indexer"
	"github.com/wanchain/pure-pq-explorer/rpc"
	"github.com/wanchain/pure-pq-explorer/store"
	"github.com/wanchain/pure-pq-explorer/web"
)

func main() {
	var (
		nodeURL  = flag.String("rpc", "http://127.0.0.1:8545", "JSON-RPC URL of the local archive node (pqnode --mode archive)")
		dbPath   = flag.String("db", "explorer.db", "SQLite database file")
		listen   = flag.String("http", "127.0.0.1:8080", "listen address for the API and web UI")
		poll     = flag.Duration("poll", time.Second, "how often to poll the node for new blocks")
		maxLag   = flag.Uint64("max-lag", 10, "/api/health returns 503 when the index is more than this many blocks behind the node")
		noIndex  = flag.Bool("no-index", false, "serve only; do not run the indexer")
		logLevel = flag.String("log-level", "info", "debug | info | warn | error")
	)
	flag.Parse()
	var lvl slog.Level
	if err := lvl.UnmarshalText([]byte(*logLevel)); err != nil {
		slog.Error("bad --log-level", "err", err)
		os.Exit(2)
	}
	slog.SetDefault(slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: lvl})))

	db, err := store.Open(*dbPath)
	if err != nil {
		slog.Error("open database", "err", err)
		os.Exit(1)
	}
	defer db.Close()
	node := rpc.New(*nodeURL)
	ix := indexer.New(node, db, *poll)

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	ui := web.FS()
	if ui == nil {
		slog.Warn("web UI not built; serving the API only (run: make ui)")
	}
	srv := api.New(db, node, ix, ui)
	srv.MaxLag = *maxLag
	hs := &http.Server{Addr: *listen, Handler: srv.Handler(), ReadHeaderTimeout: 10 * time.Second}

	errc := make(chan error, 2)
	if !*noIndex {
		go func() { errc <- ix.Run(ctx) }()
	}
	go func() {
		slog.Info("explorer listening", "http", *listen, "rpc", *nodeURL, "db", *dbPath)
		if err := hs.ListenAndServe(); !errors.Is(err, http.ErrServerClosed) {
			errc <- err
		}
	}()
	select {
	case <-ctx.Done():
	case err := <-errc:
		if err != nil {
			slog.Error("stopped", "err", err)
			stop()
			defer os.Exit(1)
		}
	}
	shut, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_ = hs.Shutdown(shut)
}
