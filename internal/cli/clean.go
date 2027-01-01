package cli

import (
	"fmt"

	"github.com/spf13/cobra"

	"github.com/ArefShojaei/Rango/internal/app"
	"github.com/ArefShojaei/Rango/internal/registry"
)

var (
	cleanRegistry string
	cleanAll      bool
	cleanYes      bool
)

var cleanCmd = &cobra.Command{
	Use:   "clean",
	Short: "Remove cached data",
	Long: `Remove cached data.

  rango clean --registry npm --yes   # drop the npm cache
  rango clean --all --yes            # drop everything

The --yes flag is required: cleaning discards downloaded packages and
they will need to be fetched again when online.`,
	RunE: func(cmd *cobra.Command, args []string) error {
		if !cleanYes {
			return fmt.Errorf("refusing to clean without --yes (this discards cached packages)")
		}
		cfg, err := loadConfig()
		if err != nil {
			return err
		}
		if !cleanAll && cleanRegistry == "" {
			return fmt.Errorf("specify --registry <slug> or --all")
		}
		if cleanRegistry != "" && !cleanAll {
			if err := registry.ValidateSlug(cleanRegistry); err != nil {
				return err
			}
		}
		a, err := app.New(cfg, newLogger())
		if err != nil {
			return err
		}
		target := cleanRegistry
		if cleanAll {
			target = "all"
		}
		if err := a.Store.Clean(target); err != nil {
			return err
		}
		fmt.Printf("cleaned %s cache (%s)\n", target, a.Store.Root())
		return nil
	},
}

func init() {
	rootCmd.AddCommand(cleanCmd)
	cleanCmd.Flags().StringVar(&cleanRegistry, "registry", "", "registry slug to clean (see `rango list`)")
	cleanCmd.Flags().BoolVar(&cleanAll, "all", false, "clean every registry")
	cleanCmd.Flags().BoolVar(&cleanYes, "yes", false, "confirm the destructive operation")
}
