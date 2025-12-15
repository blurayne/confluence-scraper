package cmd

import (
	"fmt"
	"os"
	"strings"

	"github.com/spf13/cobra"
	"github.com/spf13/viper"
)

var (
	cfgFile string
)

// rootCmd represents the base command when called without any subcommands
var rootCmd = &cobra.Command{
	Use:   "confluence-scraper",
	Short: "A tool to scrape Confluence pages and generate PDFs.",
	Long: `A command-line tool to scrape a Confluence space, save pages as HTML, 
Markdown, and PDF, and then merge the PDFs into a single document with a 
table of contents.

Configuration can be provided via command-line flags, environment variables,
or a config file (default: $HOME/.confluence-scraper.yaml).

Environment variables are prefixed with 'CONFLUENCE_'. For example, 
'--confluence-base-url' can be set via 'CONFLUENCE_BASE_URL', and 
'--token' via 'CONFLUENCE_TOKEN'. Other flags follow the pattern: 
'--output-dir' -> 'CONFLUENCE_OUTPUT_DIR', etc.

`,
	PersistentPreRunE: func(cmd *cobra.Command, args []string) error {
		headlessFlag, _ := cmd.Flags().GetBool("headless")
		noHeadlessFlag, _ := cmd.Flags().GetBool("no-headless")

		if headlessFlag && noHeadlessFlag {
			return fmt.Errorf("cannot use both --headless and --no-headless")
		}

		if noHeadlessFlag {
			viper.Set("playwright.headless", false)
		} else {
			viper.Set("playwright.headless", headlessFlag)
		}
		return nil
	},
}

// Execute adds all child commands to the root command and sets flags appropriately.
// This is called by main.main(). It only needs to happen once to the rootCmd.
func Execute() error {
	return rootCmd.Execute()
}

func init() {
	cobra.OnInitialize(initConfig)

	rootCmd.PersistentFlags().StringVar(&cfgFile, "config", "", "config file (default is $HOME/.confluence-scraper.yaml)")

	rootCmd.PersistentFlags().String("confluence-base-url", "", "Confluence base URL (without trailing slashes)")
	rootCmd.PersistentFlags().String("token", "", "Confluence API token")
	rootCmd.PersistentFlags().String("output-dir", "output", "Output directory")
	rootCmd.PersistentFlags().Int("api-rps", 4, "Max number of API requests per second")
	rootCmd.PersistentFlags().Int("api-threads", 4, "Max concurrent API threads")
	rootCmd.PersistentFlags().Int("max-pages", 3, "Maximum concurrent browser pages for PDF generation")
	rootCmd.PersistentFlags().Bool("headless", true, "Run browser in headless mode")
	rootCmd.PersistentFlags().Bool("no-headless", false, "Force the chromeless browser to run in windowed (non-headless) mode.")
	rootCmd.PersistentFlags().Bool("keep-open", false, "Keep browser open after grabbing a page")
	rootCmd.PersistentFlags().String("pdf-tool", "pdftk", "Tool for PDF merging (qpdf or pdftk)")

	viper.BindPFlag("confluence.base_url", rootCmd.PersistentFlags().Lookup("confluence-base-url"))
	viper.BindPFlag("confluence.token", rootCmd.PersistentFlags().Lookup("token"))
	viper.BindPFlag("output.dir", rootCmd.PersistentFlags().Lookup("output-dir"))
	viper.BindPFlag("confluence.api_rps", rootCmd.PersistentFlags().Lookup("api-rps"))
	viper.BindPFlag("confluence.api_threads", rootCmd.PersistentFlags().Lookup("api-threads"))
	viper.BindPFlag("playwright.max_pages", rootCmd.PersistentFlags().Lookup("max-pages"))
	viper.BindPFlag("playwright.headless", rootCmd.PersistentFlags().Lookup("headless"))
	viper.BindPFlag("playwright.keep_open", rootCmd.PersistentFlags().Lookup("keep-open"))
	viper.BindPFlag("pdf.tool", rootCmd.PersistentFlags().Lookup("pdf-tool"))

	viper.BindEnv("confluence.base_url", "CONFLUENCE_BASE_URL")
	viper.BindEnv("confluence.token", "CONFLUENCE_TOKEN")
}

// initConfig reads in config file and ENV variables if set.
func initConfig() {
	if cfgFile != "" {
		// Use config file from the flag.
		viper.SetConfigFile(cfgFile)
	} else {
		// Find home directory.
		home, err := os.UserHomeDir()
		cobra.CheckErr(err)

		// Search config in home directory with name ".confluence-scraper" (without extension).
		viper.AddConfigPath(home)
		viper.SetConfigType("yaml")
		viper.SetConfigName(".confluence-scraper")
	}

	viper.SetEnvPrefix("CONFLUENCE")
	viper.SetEnvKeyReplacer(strings.NewReplacer(".", "_"))
	viper.AutomaticEnv() // read in environment variables that match

	// If a config file is found, read it in.
	if err := viper.ReadInConfig(); err == nil {
		fmt.Fprintln(os.Stderr, "Using config file:", viper.ConfigFileUsed())
	}
}
