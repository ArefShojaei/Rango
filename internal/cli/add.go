package cli

import (
	"fmt"
	
	"github.com/spf13/cobra"
	"github.com/ArefShojaei/Rango/internal/storage"
	repositoryFactory "github.com/ArefShojaei/Rango/internal/repository"
)

const VERSION = "latest"

var addCmd = &cobra.Command{
	Use:   "add <registry> <package>",
	Short: "Add package to registry",
	Args:  cobra.ExactArgs(2),
	Run: func(cmd *cobra.Command, args []string) {
		// Package
		registry := args[0]
		
		pkg := args[1]
		
		// Repository
		repository := repositoryFactory.Create(registry, pkg, VERSION)

		tarball, filename  := repository.Fetch()

		// File process
		store := storage.New(fmt.Sprintf("./public/%s/%s", registry, pkg))
	
		store.SaveFromURL(tarball, filename)
	},
}

func init() {}