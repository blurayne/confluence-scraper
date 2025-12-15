package toc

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
	pw "github.com/playwright-community/playwright-go"
	"github.com/spf13/viper"
	"github.com/blurayne/confluence-dumper/internal/pdf"
	"github.com/blurayne/confluence-dumper/internal/playwright"
	"github.com/blurayne/confluence-dumper/internal/types"
)

var (
	tocMap map[string]*types.TOCEntry
)

func Generate() error {
	if err := playwright.Init(); err != nil {
		return fmt.Errorf("could not initialize playwright: %w", err)
	}
	defer playwright.Close()

	log.Println("--- Starting TOC generation and PDF merge pass ---")

	pages, err := loadPagesFromCache()
	if err != nil {
		return fmt.Errorf("failed to load pages from cache: %v", err)
	}
	log.Printf("Successfully loaded %d pages from JSON cache.", len(pages))
	if len(pages) == 0 {
		return fmt.Errorf("no pages found in cache. Please run the first pass without '-toc-pass' first")
	}

	tocHTML, rootPage, err := buildTOC(pages)
	if err != nil {
		return fmt.Errorf("failed to build hierarchical TOC: %v", err)
	}
	log.Printf("Generated hierarchical TOC rooted at: %s", rootPage.Title)

	outputDir := viper.GetString("output.dir")
	tocPDFPath := filepath.Join(outputDir, "Master_TOC_Page.pdf")
	if err := generateTOCPdf(tocHTML, tocPDFPath); err != nil {
		return fmt.Errorf("failed to generate TOC PDF: %v", err)
	}
	log.Printf("Generated TOC PDF: %s", tocPDFPath)

	if err := mergePdfs(pages, tocPDFPath, tocMap[rootPage.ID]); err != nil {
		return fmt.Errorf("failed during PDF merging phase: %v", err)
	}
	log.Println("--- TOC Pass Complete. Check 'Master_Document.pdf' for results. ---")

	return nil
}

func buildTOC(pages map[string]types.Page) (string, types.Page, error) {
	var rootPage types.Page
	rootAncestorCount := -1
	tocMap = make(map[string]*types.TOCEntry)

	for _, page := range pages {
		entry := &types.TOCEntry{
			PageID:   page.ID,
			Title:    page.Title,
			Slug:     slug.Make(page.Title),
			Children: make([]*types.TOCEntry, 0),
		}
		tocMap[page.ID] = entry

		ancestorCount := len(page.Ancestors)
		if rootAncestorCount == -1 || ancestorCount < rootAncestorCount {
			rootAncestorCount = ancestorCount
			rootPage = page
		}
	}

	if rootPage.ID == "" {
		return "", types.Page{}, fmt.Errorf("could not determine root page")
	}

	rootEntries := make([]*types.TOCEntry, 0)
	allIDs := make(map[string]struct{})
	for id := range pages {
		allIDs[id] = struct{}{}
	}

	for _, page := range pages {
		if len(page.Ancestors) > 0 {
			parentID := page.Ancestors[len(page.Ancestors)-1].ID
			if parentEntry, ok := tocMap[parentID]; ok {
				childEntry := tocMap[page.ID]
				parentEntry.Children = append(parentEntry.Children, childEntry)
			} else if page.ID == rootPage.ID {
				rootEntries = append(rootEntries, tocMap[page.ID])
			}
		} else {
			rootEntries = append(rootEntries, tocMap[page.ID])
		}
	}

	rootEntry := tocMap[rootPage.ID]

	var sortTOC func([]*types.TOCEntry)
	sortTOC = func(entries []*types.TOCEntry) {
		sort.Slice(entries, func(i, j int) bool {
			return entries[i].Title < entries[j].Title
		})
		for _, entry := range entries {
			sortTOC(entry.Children)
		}
	}
	sortTOC(rootEntry.Children)

	var sb strings.Builder
	sb.WriteString("<!DOCTYPE html><html><head><title>Table of Contents</title>")
	sb.WriteString("<style>body { font-family: sans-serif; margin: 40px; } ul { list-style: none; padding-left: 20px; } li { margin-bottom: 8px; } a { text-decoration: none; color: #1050a0; } h1 { border-bottom: 2px solid #ccc; padding-bottom: 10px; }</style>")
	sb.WriteString("</head><body>")
	sb.WriteString(fmt.Sprintf("<h1>%s</h1>", rootEntry.Title))

	var renderTOC func(*types.TOCEntry)
	renderTOC = func(entry *types.TOCEntry) {
		anchorID := fmt.Sprintf("page-%s", entry.PageID)
		sb.WriteString(fmt.Sprintf(`<li><a href="#%s">%s</a>`, anchorID, entry.Title))
		if len(entry.Children) > 0 {
			sb.WriteString("<ul>")
			for _, child := range entry.Children {
				renderTOC(child)
			}
			sb.WriteString("</ul>")
		}
		sb.WriteString("</li>")
	}

	sb.WriteString("<ul>")
	for _, child := range rootEntry.Children {
		renderTOC(child)
	}
	sb.WriteString("</ul>")
	sb.WriteString("</body></html>")

	return sb.String(), rootPage, nil
}

func generateTOCPdf(htmlContent string, pdfFilepath string) error {
	browser := playwright.GetBrowser()
	p, err := browser.NewPage()
	if err != nil {
		return fmt.Errorf("could not init page: %v", err)
	}
	defer p.Close()

	if err := p.SetContent(htmlContent); err != nil {
		return fmt.Errorf("could not set HTML content: %v", err)
	}

	p.WaitForLoadState(pw.PageWaitForLoadStateOptions{
		State:   pw.LoadStateNetworkidle,
		Timeout: pw.Float(30000),
	})

	_, err = p.PDF(pw.PagePdfOptions{
		Path:            pw.String(pdfFilepath),
		PrintBackground: pw.Bool(true),
		Margin: &pw.Margin{
			Top:    pw.String("20mm"),
			Right:  pw.String("20mm"),
			Bottom: pw.String("20mm"),
			Left:   pw.String("20mm"),
		},
	})
	if err != nil {
		return fmt.Errorf("could not create TOC PDF: %v", err)
	}
	return nil
}

func mergePdfs(pages map[string]types.Page, tocPDFPath string, rootEntry *types.TOCEntry) error {
	var orderedContentEntries []*types.TOCEntry
	for _, child := range rootEntry.Children {
		buildOrderedMergeList(child, &orderedContentEntries)
	}

	pageOffsets := make(map[string]int)
	var mergeFilePaths []string
	currentPageCount := 0
	outputDir := viper.GetString("output.dir")

	for _, entry := range orderedContentEntries {
		filenameBase := fmt.Sprintf("%s-%s", entry.PageID, entry.Slug)
		pdfPath := filepath.Join(outputDir, filenameBase+".pdf")

		pageCount := 0
		if _, err := os.Stat(pdfPath); err == nil {
			pageCount, err = pdf.GetPageCount(pdfPath)
			if err != nil {
				log.Printf("Warning: Failed to get page count for %s. Skipping: %v", pdfPath, err)
				continue
			}

			pageOffsets[entry.PageID] = currentPageCount + 1
			mergeFilePaths = append(mergeFilePaths, pdfPath)
			currentPageCount += pageCount
		} else {
			log.Printf("Warning: PDF file not found for page ID %s (Title: %s). Skipping.", entry.PageID, entry.Title)
		}
	}

	if err := writeOrderedMergeListJSON(orderedContentEntries, pageOffsets); err != nil {
		log.Printf("Warning: Failed to write ordered merge list JSON: %v", err)
	}

	if len(mergeFilePaths) == 0 {
		log.Println("No content PDFs found to merge. Skipping final merge.")
		return nil
	}

	// Prepend TOC pdf to the beginning of the merge list
	mergeFilePaths = append([]string{tocPDFPath}, mergeFilePaths...)
	for pageID := range pageOffsets {
		pageOffsets[pageID] += 1 // every page is shifted by 1 page (the TOC)
	}

	return pdf.Merge(mergeFilePaths, rootEntry, pageOffsets)
}

func buildOrderedMergeList(entry *types.TOCEntry, orderedList *[]*types.TOCEntry) {
	*orderedList = append(*orderedList, entry)
	for _, child := range entry.Children {
		buildOrderedMergeList(child, orderedList)
	}
}

func writeOrderedMergeListJSON(orderedEntries []*types.TOCEntry, pageOffsets map[string]int) error {
	outputDir := viper.GetString("output.dir")
	jsonFilePath := filepath.Join(outputDir, "ordered_merge_list.json")

	var finalEntries []types.OrderedPageEntry
	for i, entry := range orderedEntries {
		if startPage, ok := pageOffsets[entry.PageID]; ok && startPage > 0 {
			finalEntries = append(finalEntries, types.OrderedPageEntry{
				Index:     i,
				PageID:    entry.PageID,
				Title:     entry.Title,
				Slug:      entry.Slug,
				StartPage: startPage,
			})
		}
	}

	jsonOutput, err := json.MarshalIndent(finalEntries, "", " ")
	if err != nil {
		return fmt.Errorf("failed to marshal ordered merge list JSON: %w", err)
	}

	if err := ioutil.WriteFile(jsonFilePath, jsonOutput, 0644); err != nil {
		return fmt.Errorf("failed to write ordered merge list JSON file: %w", err)
	}

	log.Printf(" -> Wrote final merge order (with page offsets) to %s", jsonFilePath)
	return nil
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
