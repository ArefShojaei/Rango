package cli

import (
	"context"
	"fmt"

	"github.com/spf13/cobra"

	"github.com/ArefShojaei/Rango/internal/app"
	"github.com/ArefShojaei/Rango/internal/prefetch"
	"github.com/ArefShojaei/Rango/internal/registry"
)

var addCmd = &cobra.Command{
	Use:   "add <registry> <spec> [spec...]",
	Short: "Mirror a single package (and its metadata) into the cache",
	Long: `Mirror a single package into the local cache.

Spec formats:

  npm        lodash | lodash@4.17.21
  pypi       requests | requests==2.31.0
  go         github.com/pkg/errors | github.com/pkg/errors@v0.9.1
  cargo      serde | serde@1.0.195
  gems       rake | rake@13.0.6
  maven      org.apache.commons:commons-lang3:3.14.0
  nuget      Newtonsoft.Json | Newtonsoft.Json:13.0.3
  packagist  monolog/monolog | monolog/monolog:3.5.0
  pub        path

Examples:

  rango add npm lodash
  rango add pypi requests==2.31.0
  rango add go github.com/pkg/errors
  rango add maven org.apache.commons:commons-lang3:3.14.0`,
	Args: cobra.MinimumNArgs(2),
	RunE: func(cmd *cobra.Command, args []string) error {
		slug := args[0]
		if err := registry.ValidateSlug(slug); err != nil {
			return err
		}
		cfg, err := loadConfig()
		if err != nil {
			return err
		}
		logger := newLogger()
		a, err := app.New(cfg, logger)
		if err != nil {
			return err
		}
		ctx := context.Background()
		base, stop, err := a.StartEphemeral(ctx)
		if err != nil {
			return err
		}
		defer func() { _ = stop() }()
		client := prefetch.NewClient(base, logger)

		failed := 0
		for _, spec := range args[1:] {
			res, err := prefetch.Add(ctx, client, slug, spec)
			if err != nil {
				fmt.Printf("  fail  %s: %v\n", spec, err)
				failed++
				continue
			}
			fmt.Printf("  ok    %s (%d requests cached)\n", spec, res.Requests)
		}
		if failed > 0 {
			return fmt.Errorf("%d of %d packages failed", failed, len(args)-1)
		}
		return nil
	},
}

func init() {
	rootCmd.AddCommand(addCmd)
}
