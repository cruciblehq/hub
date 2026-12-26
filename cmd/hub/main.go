package main

import (
	"context"
	"database/sql"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"syscall"
	"time"

	"github.com/cruciblehq/crux/crex"
	"github.com/cruciblehq/crux/xhttp"
	"github.com/cruciblehq/crux/xos"
	"github.com/cruciblehq/hub/server"
	"github.com/cruciblehq/hub/store"
	_ "modernc.org/sqlite" // Registers the "sqlite" driver that openDB opens the database with.
)

const (
	defaultDBPath         = "./hub.db"         // Default SQLite database path.
	defaultArchiveRoot    = "./archives"       // Default directory for archive storage.
	defaultPort           = "8080"             // Default HTTP server port.
	defaultMaxArchiveSize = 2 << 30            // Default most bytes the body of a release creation may have (2 GiB).
	envDBPath             = "DB_PATH"          // Environment variable that overrides the SQLite database path.
	envArchiveRoot        = "ARCHIVE_ROOT"     // Environment variable that overrides the archive storage directory.
	envPort               = "PORT"             // Environment variable that overrides the HTTP server port.
	envMaxArchiveSize     = "MAX_ARCHIVE_SIZE" // Environment variable that overrides the archive size limit, in bytes.
	readHeaderTimeout     = 15 * time.Second   // Longest time a client may take to send the request headers.
	idleTimeout           = 120 * time.Second  // Longest time an idle keep-alive connection stays open.
	shutdownTimeout       = 10 * time.Second   // Longest time to wait for open requests when shutting down.
)

// Returns the SQLite database path, from the environment or the default.
func dbPath() string {
	if p := os.Getenv(envDBPath); p != "" {
		return p
	}
	return defaultDBPath
}

// Returns the archive storage directory, from the environment or the default.
func archiveRoot() string {
	if p := os.Getenv(envArchiveRoot); p != "" {
		return p
	}
	return defaultArchiveRoot
}

// Returns the HTTP server port, from the environment or the default.
func port() string {
	if p := os.Getenv(envPort); p != "" {
		return p
	}
	return defaultPort
}

// Returns the archive size limit in bytes, from the environment or the default.
//
// Fails when the environment holds something other than a positive whole number.
func maxArchiveSize() (int64, error) {
	value := os.Getenv(envMaxArchiveSize)
	if value == "" {
		return defaultMaxArchiveSize, nil
	}
	n, err := strconv.ParseInt(value, 10, 64)
	if err != nil || n <= 0 {
		return 0, crex.Fail(nil).
			Description("cannot read the archive size limit").
			Reason("%s is %q, which is not a positive whole number of bytes", crex.Safe(envMaxArchiveSize), value).
			Recovery("Set %s to a positive whole number of bytes, or unset it to use the default of %d bytes.", crex.Safe(envMaxArchiveSize), crex.Safe(defaultMaxArchiveSize)).
			Blame(crex.BlameUser).
			Err()
	}
	return n, nil
}

// Returns the hub's logger, which writes JSON records.
func logger() *slog.Logger {
	return slog.New(crex.NewHandler(slog.LevelInfo).SetFormatter(&crex.JSONFormatter{Verbose: true}))
}

// Starts the hub and serves the registry API until an interrupt signal.
func main() {
	logger := logger()
	if err := serve(logger); err != nil {
		crex.LogError(logger, err)
		os.Exit(1)
	}
	logger.Info("server exited")
}

// Opens the database and the registry store, and serves the registry API
// until an interrupt signal arrives.
func serve(logger *slog.Logger) error {
	limit, err := maxArchiveSize()
	if err != nil {
		return err
	}
	db, err := openDB()
	if err != nil {
		return err
	}
	defer closeDB(logger, db)

	reg, err := openStore(logger, db)
	if err != nil {
		return err
	}
	handler, err := server.NewHandler(reg, logger, limit)
	if err != nil {
		return crex.From(err).
			Description("cannot create the request handler").
			Err()
	}
	return run(logger, newServer(handler), limit)
}

// Serves srv until an interrupt signal arrives, then shuts it down gracefully.
//
// limit is the archive size limit, which the first record shows.
func run(logger *slog.Logger, srv *http.Server, limit int64) error {
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	logger.Info("starting hub server",
		"address", srv.Addr,
		"database", dbPath(),
		"archives", archiveRoot(),
		"maximum_archive_size", limit,
	)
	ln, err := net.Listen("tcp", srv.Addr)
	if err != nil {
		return crex.From(crex.Explain(err)).
			Description("cannot listen for the registry API").
			Detail("address", srv.Addr).
			Err()
	}
	if err := xhttp.Serve(ctx, srv, ln, shutdownTimeout); err != nil {
		return crex.From(crex.Explain(err)).
			Description("cannot serve the registry API").
			Detail("address", srv.Addr).
			Err()
	}
	return nil
}

// Opens the SQLite database.
func openDB() (*sql.DB, error) {
	db, err := sql.Open("sqlite", fmt.Sprintf("%s?_pragma=foreign_keys(1)", dbPath()))
	if err != nil {
		return nil, crex.From(err).
			Description("cannot open the database").
			Detail("path", dbPath()).
			Err()
	}
	return db, nil
}

// Closes db, logging a failure, since the hub is stopping.
func closeDB(logger *slog.Logger, db *sql.DB) {
	if err := db.Close(); err != nil {
		crex.LogError(logger, crex.From(crex.Explain(err)).
			Description("cannot close the database").
			Detail("path", dbPath()).
			Err())
	}
}

// Creates the archive directory and the registry store on db.
func openStore(logger *slog.Logger, db *sql.DB) (*store.SQLStore, error) {
	root := archiveRoot()
	if err := os.MkdirAll(root, xos.DefaultDirMode); err != nil {
		return nil, crex.From(crex.Explain(err)).
			Description("cannot create the archive directory").
			Reason("%s could not be created", root).
			Recovery("Set %s to a directory hub can create and write, then restart hub.", crex.Safe(envArchiveRoot)).
			Err()
	}
	reg, err := store.New(context.Background(), db, root, logger)
	if err != nil {
		return nil, crex.From(crex.Explain(err)).
			Description("cannot open the registry store").
			Detail("path", dbPath()).
			Err()
	}
	return reg, nil
}

// Builds the HTTP server for handler on the configured port.
func newServer(handler http.Handler) *http.Server {
	return &http.Server{
		Addr:    fmt.Sprintf(":%s", port()),
		Handler: handler,

		// ReadTimeout and WriteTimeout are intentionally left unset (0,
		// unlimited) because archive uploads and downloads can be large and
		// slow. ReadHeaderTimeout still bounds slow-header attacks.
		ReadHeaderTimeout: readHeaderTimeout,
		IdleTimeout:       idleTimeout,
	}
}
