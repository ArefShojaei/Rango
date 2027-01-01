package cli

import (
	"fmt"
	"text/tabwriter"

	"github.com/spf13/cobra"

	"github.com/ArefShojaei/Rango/internal/config"
	"github.com/ArefShojaei/Rango/internal/registry"
)

var listCmd = &cobra.Command{
	Use:   "list",
	Short: "List supported registries",
	RunE: func(cmd *cobra.Command, args []string) error {
		cfg, err := loadConfig()
		if err != nil {
			return err
		}
		w := tabwriter.NewWriter(cmd.OutOrStdout(), 0, 4, 2, ' ', 0)
		fmt.Fprintln(w, "SLUG\tREGISTRY\tLOCAL ROUTE\tUPSTREAM\tSTATUS")
		for _, slug := range registry.Slugs() {
			reg, _ := registry.Find(slug)
			status := "enabled"
			if c, ok := cfg.Registries[slug]; ok && c.Enabled != nil && !*c.Enabled {
				status = "disabled"
			}
			prefix := "-"
			if rt, ok := reg.BaseRoute(); ok {
				prefix = rt.Prefix
			}
			upstream := "-"
			for _, rt := range reg.Routes {
				if rt.Upstream != "" {
					upstream = rt.Upstream
					break
				}
			}
			fmt.Fprintf(w, "%s\t%s\t%s\t%s\t%s\n", reg.Slug, reg.Name, prefix, upstream, status)
		}
		return w.Flush()
	},
}

func init() {
	rootCmd.AddCommand(listCmd)
}

// ensure config import is used even if flags change later
var _ = config.Default
