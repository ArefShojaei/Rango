package cli

import (
	"context"
	"fmt"

	"github.com/spf13/cobra"

	"github.com/ArefShojaei/Rango/internal/app"
	"github.com/ArefShojaei/Rango/internal/prefetch"
)

var prefetchCmd = &cobra.Command{
	Use:   "prefetch [paths...]",
	Short: "Warm the cache from lockfiles before going offline",
	Long: `Warm the mirror cache from dependency lockfiles.

Rango spins up an embedded mirror, replays the requests a real package
manager would make for every dependency and stores them in the cache.
Supported lockfiles:

  npm        package-lock.json, npm-shrinkwrap.json, yarn.lock (v1)
  pip        requirements.txt
  go         go.sum
  cargo      Cargo.lock
  rubygems   Gemfile.lock
  composer   composer.lock
  nuget      packages.lock.json

Pass files or directories (directories are scanned recursively).`,
	Args: cobra.MinimumNArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		cfg, err := loadConfig()
		if err != nil {
			return err
		}
		logger := newLogger()
		a, err := app.New(cfg, logger)
		if err != nil {
			return err
		}

		files, err := prefetch.Collect(args)
		if err != nil {
			return err
		}
		if len(files) == 0 {
			fmt.Println("no known lockfiles found in the given paths")
			return nil
		}

		ctx := context.Background()
		base, stop, err := a.StartEphemeral(ctx)
		if err != nil {
			return err
		}
		defer func() { _ = stop() }()
		client := prefetch.NewClient(base, logger)

		totalErrors := 0
		for _, file := range files {
			w := prefetch.Detect(file)
			if w == nil {
				fmt.Printf("  skip  %s (unknown format)\n", file)
				continue
			}
			fmt.Printf("  warm  %s [%s]\n", file, w.Name())
			res, err := w.Warm(ctx, client, file)
			if err != nil {
				fmt.Printf("  fail  %s: %v\n", file, err)
				totalErrors++
				continue
			}
			status := "ok"
			if res.HasErrors() {
				status = fmt.Sprintf("%d errors", len(res.Errors))
				totalErrors += len(res.Errors)
			}
			fmt.Printf("  done  %s — %d packages, %d requests (%s)\n",
				file, res.Packages, res.Requests, status)
			for _, e := range res.Errors {
				fmt.Printf("        ! %s\n", e)
			}
		}
		reqs, fails := client.Stats()
		fmt.Printf("\nPrefetch complete: %d requests, %d failures, cache at %s\n",
			reqs, fails, a.Store.Root())
		if totalErrors > 0 {
			return fmt.Errorf("%d warnings/errors during prefetch", totalErrors)
		}
		return nil
	},
}

func init() {
	rootCmd.AddCommand(prefetchCmd)
}
