package cmd

import (
	"fmt"

	"github.com/spf13/cobra"
	"github.com/spf13/viper"
	"github.com/blurayne/confluence-dumper/internal/processor"
)

// grabCmd represents the grab command
var grabCmd = &cobra.Command{
	Use:   "grab",
	Short: "Grabs pages from Confluence and saves them locally.",
	Long:  `Scrapes pages from a Confluence space or a specific page, and saves them as HTML, Markdown, and PDF files.`,
	RunE: func(cmd *cobra.Command, args []string) error {
		spaceKey, _ := cmd.Flags().GetString("space-key")
		pageID, _ := cmd.Flags().GetString("page-id")

		if pageID == "" && spaceKey == "" {
			return fmt.Errorf("either --space-key or --page-id must be provided")
		}

		p, err := processor.New()
		if err != nil {
			return err
		}
		defer p.Close()

		return p.GrabPages(spaceKey, pageID)
	},
}

func init() {
	rootCmd.AddCommand(grabCmd)

	grabCmd.Flags().String("space-key", "", "Space key (e.g., 'NMC') for the first pass (scraping).")
	grabCmd.Flags().String("page-id", "", "Only process and dump the page with the given Page ID (e.g., '12345').")
	grabCmd.Flags().Bool("overwrite-pdf", false, "Overwrite existing PDF files.")
	grabCmd.Flags().Bool("overwrite-json", false, "Overwrite existing page JSON metadata cache.")
	grabCmd.Flags().Bool("overwrite-all", false, "Overwrite ALL existing files (PDFs and JSON metadata).")
	grabCmd.Flags().String("find-string", "", "Plain text string to search for on the webpage.")
	grabCmd.Flags().String("find-regex", "", "Regex pattern to search for on the webpage.")

	viper.BindPFlag("processor.space_key", grabCmd.Flags().Lookup("space-key"))
	viper.BindPFlag("processor.page_id", grabCmd.Flags().Lookup("page-id"))
	viper.BindPFlag("processor.overwrite_pdf", grabCmd.Flags().Lookup("overwrite-pdf"))
	viper.BindPFlag("processor.overwrite_json", grabCmd.Flags().Lookup("overwrite-json"))
	viper.BindPFlag("processor.overwrite_all", grabCmd.Flags().Lookup("overwrite-all"))
	viper.BindPFlag("processor.find_string", grabCmd.Flags().Lookup("find-string"))
	viper.BindPFlag("processor.find_regex", grabCmd.Flags().Lookup("find-regex"))
}
