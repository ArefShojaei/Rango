package cli

import (
	"fmt"

	"github.com/spf13/cobra"

	"github.com/ArefShojaei/Rango/internal/registry"
)

var configCmd = &cobra.Command{
	Use:   "config [registry]",
	Short: "Print client-side configuration snippets",
	Long: `Print client-side configuration snippets for one registry
(or an overview when no registry is given).

Assumes Rango is running at http://127.0.0.1:8080; adjust the host or
set server.public_url in rango.yaml when serving on another address.`,
	Args: cobra.MaximumNArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		cfg, err := loadConfig()
		if err != nil {
			return err
		}
		host := cfg.Server.Host
		if host == "" || host == "0.0.0.0" || host == "::" {
			host = "127.0.0.1"
		}
		base := fmt.Sprintf("http://%s:%d", host, cfg.Server.Port)
		if cfg.Server.PublicURL != "" {
			base = cfg.Server.PublicURL
		}

		if len(args) == 0 {
			fmt.Println("Point your package managers at Rango. Detailed snippets: rango config <registry>")
			fmt.Println()
			for _, slug := range registry.Slugs() {
				reg, _ := registry.Find(slug)
				prefix := ""
				if rt, ok := reg.BaseRoute(); ok {
					prefix = rt.Prefix
				}
				fmt.Printf("  %-12s %-28s %s%s\n", reg.Slug, reg.Name, base, prefix)
			}
			return nil
		}

		reg, ok := registry.Find(args[0])
		if !ok {
			return fmt.Errorf("unknown registry %q (supported: %v)", args[0], registry.Slugs())
		}
		fmt.Printf("# %s — %s\n", reg.Name, reg.Description)
		fmt.Printf("# package managers: %s\n\n", reg.PackageManagers)
		fmt.Println(reg.ConfigHint)
		return nil
	},
}

func init() {
	rootCmd.AddCommand(configCmd)
}
