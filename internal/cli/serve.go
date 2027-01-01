package cli

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"syscall"

	"github.com/spf13/cobra"

	"github.com/ArefShojaei/Rango/internal/app"
)

var (
	serveHost    string
	servePort    int
	serveOffline bool
	serveCache   string
)

var serveCmd = &cobra.Command{
	Use:   "serve",
	Short: "Run the local mirror server",
	Long: `Run the local mirror server.

While online, Rango proxies and caches every request. When an upstream
is unreachable (or --offline is set), cached metadata is served stale
and cached artifacts are served as-is.`,
	RunE: func(cmd *cobra.Command, args []string) error {
		cfg, err := loadConfig()
		if err != nil {
			return err
		}
		if cmd.Flags().Changed("host") {
			cfg.Server.Host = serveHost
		}
		if cmd.Flags().Changed("port") {
			cfg.Server.Port = servePort
		}
		if cmd.Flags().Changed("cache-dir") {
			cfg.Cache.Dir = serveCache
		}
		if serveOffline {
			cfg.Offline = true
		}
		logger := newLogger()

		a, err := app.New(cfg, logger)
		if err != nil {
			return err
		}

		ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
		defer stop()

		fmt.Printf("Rango mirror listening on %s (cache: %s, offline: %v)\n",
			a.Addr(), a.Store.Root(), cfg.Offline)
		fmt.Println("Press Ctrl+C to stop.")
		return a.Run(ctx)
	},
}

func init() {
	rootCmd.AddCommand(serveCmd)
	serveCmd.Flags().StringVar(&serveHost, "host", "", "listen host (default: 127.0.0.1)")
	serveCmd.Flags().IntVar(&servePort, "port", 0, "listen port (default: 8080)")
	serveCmd.Flags().BoolVar(&serveOffline, "offline", false, "never contact upstreams; serve from cache only")
	serveCmd.Flags().StringVar(&serveCache, "cache-dir", "", "cache directory (default: ~/.cache/rango)")
}
