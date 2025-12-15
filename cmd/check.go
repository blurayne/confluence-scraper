package cmd

import (
	"github.com/spf13/cobra"
	"github.com/blurayne/confluence-dumper/internal/integrity"
)

// checkCmd represents the check command
var checkCmd = &cobra.Command{
	Use:   "check",
	Short: "Checks the integrity of the downloaded Confluence data.",
	Long:  `Verifies that all referenced children have JSON files and that all pages with JSON files have corresponding PDF files.`,
	RunE: func(cmd *cobra.Command, args []string) error {
		return integrity.CheckData()
	},
}

func init() {
	rootCmd.AddCommand(checkCmd)
}
