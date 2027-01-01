// Package cli defines the Rango command-line interface.
package cli

import (
	"log/slog"
	"os"

	"github.com/spf13/cobra"

	"github.com/ArefShojaei/Rango/internal/config"
)

var (
	configPath string
	verbose    bool
	logger     *slog.Logger
)

var rootCmd = &cobra.Command{
	Use:   "rango",
	Short: "Rango — a local package registry mirror for offline-first development",
	Long: `Rango is a local mirror for package registries (npm, PyPI, Go, Cargo,
Maven, RubyGems, NuGet, Packagist, CRAN, CPAN, Pub and more).

Run "rango serve" and point your package managers at it. While online
everything is transparently cached; when the network goes away, Rango
keeps serving from its local cache. Use "rango prefetch" to warm the
cache from lockfiles before going offline.`,
	SilenceUsage: true,
}

// Execute runs the CLI (entry point of the binary).
func Execute() {
	if err := rootCmd.Execute(); err != nil {
		os.Exit(1)
	}
}

func init() {
	rootCmd.PersistentFlags().StringVarP(&configPath, "config", "c", "", "config file (default: ./rango.yaml or ~/.config/rango/config.yaml)")
	rootCmd.PersistentFlags().BoolVarP(&verbose, "verbose", "v", false, "verbose logging")
}

// loadConfig loads config and applies CLI overrides.
func loadConfig() (*config.Config, error) {
	cfg, err := config.Load(configPath)
	if err != nil {
		return nil, err
	}
	return cfg, nil
}

// newLogger builds the process logger.
func newLogger() *slog.Logger {
	level := slog.LevelInfo
	if verbose {
		level = slog.LevelDebug
	}
	return slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: level}))
}
