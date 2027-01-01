package cli

import (
	"fmt"
	"sort"
	"text/tabwriter"

	"github.com/spf13/cobra"

	"github.com/ArefShojaei/Rango/internal/app"
)

func humanBytes(n int64) string {
	const unit = 1024
	if n < unit {
		return fmt.Sprintf("%d B", n)
	}
	div, exp := int64(unit), 0
	for m := n / unit; m >= unit; m /= unit {
		div *= unit
		exp++
	}
	return fmt.Sprintf("%.1f %ciB", float64(n)/float64(div), "KMGTPE"[exp])
}

var statusCmd = &cobra.Command{
	Use:   "status",
	Short: "Show cache statistics per registry",
	RunE: func(cmd *cobra.Command, args []string) error {
		cfg, err := loadConfig()
		if err != nil {
			return err
		}
		a, err := app.New(cfg, newLogger())
		if err != nil {
			return err
		}
		stats, err := a.Store.Stats()
		if err != nil {
			return err
		}
		if len(stats) == 0 {
			fmt.Printf("cache is empty (%s)\n", a.Store.Root())
			fmt.Println("run `rango serve` and install packages, or use `rango prefetch` to warm it")
			return nil
		}
		w := tabwriter.NewWriter(cmd.OutOrStdout(), 0, 4, 2, ' ', 0)
		fmt.Fprintln(w, "REGISTRY\tCACHED FILES\tSIZE")
		names := make([]string, 0, len(stats))
		for name := range stats {
			names = append(names, name)
		}
		sort.Strings(names)
		var totalFiles, totalBytes int64
		for _, name := range names {
			st := stats[name]
			totalFiles += st.Files
			totalBytes += st.Bytes
			fmt.Fprintf(w, "%s\t%d\t%s\n", name, st.Files, humanBytes(st.Bytes))
		}
		fmt.Fprintf(w, "TOTAL\t%d\t%s\n", totalFiles, humanBytes(totalBytes))
		_ = w.Flush()
		fmt.Printf("\ncache directory: %s\n", a.Store.Root())
		return nil
	},
}

func init() {
	rootCmd.AddCommand(statusCmd)
}
