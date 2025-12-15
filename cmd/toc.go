package cmd

import (
	"github.com/spf13/cobra"
	"github.com/blurayne/confluence-dumper/internal/toc"
)

// tocCmd represents the toc command
var tocCmd = &cobra.Command{
	Use:   "toc",
	Short: "Generates a Table of Contents and merges PDFs.",
	Long:  `Generates a Table of Contents from the downloaded pages and merges all PDFs into a single document.`,
	RunE: func(cmd *cobra.Command, args []string) error {
		return toc.Generate()
	},
}

func init() {
	rootCmd.AddCommand(tocCmd)
}
