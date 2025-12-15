package integrity

import (
	"encoding/json"
	"fmt"
	"io/ioutil"
	"log"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/gosimple/slug"
	"github.com/spf13/viper"
	"github.com/blurayne/confluence-dumper/internal/types"
)

func CheckData() error {
	log.Println("Running pre-TOC data integrity check...")
	pages, err := loadPagesFromCache()
	if err != nil {
		return fmt.Errorf("failed to load pages from cache for integrity check: %v", err)
	}

	missingJSON, missingPDF := checkDataIntegrity(pages)

	if len(missingJSON) > 0 {
		return fmt.Errorf("FATAL: Found %d page IDs referenced as children but missing JSON metadata (cache). Please re-run the scraping pass (-target) to fetch them. Missing IDs: %v", len(missingJSON), missingJSON)
	}

	if len(missingPDF) > 0 {
		log.Printf("WARNING: Found %d pages with JSON metadata but missing a PDF file. The TOC will proceed, but these pages will be missing from the final document. Missing PDFs: %v", len(missingPDF), missingPDF)
	}
	return nil
}

func checkDataIntegrity(pages map[string]types.Page) (missingJSON []string, missingPDF []string) {
	log.Println("--- Starting Data Integrity Check ---")

	cachedIDs := make(map[string]struct{})
	for id := range pages {
		cachedIDs[id] = struct{}{}
	}

	referencedIDs := make(map[string]struct{})

	for _, page := range pages {
		for _, child := range page.Children.Page.Results {
			referencedIDs[child.ID] = struct{}{}
		}
	}

	for id := range referencedIDs {
		if _, ok := cachedIDs[id]; !ok {
			missingJSON = append(missingJSON, id)
		}
	}

	for id, page := range pages {
		pdfPath := getPagePdfFilename(id, page.Title)
		if _, err := os.Stat(pdfPath); os.IsNotExist(err) {
			missingPDF = append(missingPDF, fmt.Sprintf("%s (Title: %s)", id, page.Title))
		}
	}

	sort.Strings(missingJSON)
	sort.Strings(missingPDF)

	if len(missingJSON) == 0 && len(missingPDF) == 0 {
		log.Println("✅ Data integrity check passed: No missing JSON or PDF files found.")
	} else {
		log.Println("⚠️ Data integrity check found missing files.")
	}

	return missingJSON, missingPDF
}

func getPagePdfFilename(pageID string, pageTitle string) string {
	outputDir := viper.GetString("output.dir")
	filenameBase := fmt.Sprintf("%s-%s", pageID, slug.Make(pageTitle))
	return filepath.Join(outputDir, filenameBase+".pdf")
}

func loadPagesFromCache() (map[string]types.Page, error) {
	outputDir := viper.GetString("output.dir")
	pages := make(map[string]types.Page)
	err := os.MkdirAll(outputDir, os.ModePerm)
	if err != nil {
		return nil, fmt.Errorf("could not create output directory: %v", err)
	}

	files, err := ioutil.ReadDir(outputDir)
	if err != nil {
		return nil, fmt.Errorf("could not read output directory: %v", err)
	}

	for _, file := range files {
		if strings.HasSuffix(file.Name(), ".page.json") {
			filePath := filepath.Join(outputDir, file.Name())
			data, err := ioutil.ReadFile(filePath)
			if err != nil {
				log.Printf("Error reading %s: %v", filePath, err)
				continue
			}

			var page types.Page
			if err := json.Unmarshal(data, &page); err != nil {
				log.Printf("Error unmarshalling JSON from %s: %v", filePath, err)
				continue
			}
			pages[page.ID] = page
		}
	}
	return pages, nil
}
