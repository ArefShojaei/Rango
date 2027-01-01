package cli

import (
	"fmt"

	"github.com/spf13/cobra"

	"github.com/ArefShojaei/Rango/internal/version"
)

var versionCmd = &cobra.Command{
	Use:   "version",
	Short: "Print the Rango version",
	Run: func(cmd *cobra.Command, args []string) {
		fmt.Printf("rango %s\n", version.Version)
	},
}

func init() {
	rootCmd.AddCommand(versionCmd)
}
