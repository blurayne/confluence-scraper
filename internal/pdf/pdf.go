package pdf

import (
	"encoding/json"
	"fmt"
	"io/ioutil"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/spf13/viper"
	"github.com/blurayne/confluence-dumper/internal/types"
)

func Merge(mergeFilePaths []string, rootEntry *types.TOCEntry, pageOffsets map[string]int) error {

pdfTool := viper.GetString("pdf.tool")
	switch strings.ToLower(pdfTool) {
	case "qpdf":
		return mergeWithQpdf(mergeFilePaths, rootEntry, pageOffsets)
	case "pdftk":
		return mergeWithPdftk(mergeFilePaths, rootEntry, pageOffsets)
	default:
		return fmt.Errorf("unrecognized PDF tool: %s. Must be 'qpdf' or 'pdftk'", pdfTool)
	}
}

func GetPageCount(pdfPath string) (int, error) {
	cmd := exec.Command("qpdf", "--show-npages", pdfPath)
	output, err := cmd.Output()
	if err != nil {
		if strings.Contains(err.Error(), "executable file not found") {
			log.Printf("Warning: qpdf not found for page counting. Trying pdftk.")
			return getPageCountPdftk(pdfPath)
		}
		return 0, fmt.Errorf("failed to get page count for %s (qpdf): %w, output: %s", pdfPath, err, output)
	}

	countStr := strings.TrimSpace(string(output))
	count, err := strconv.Atoi(countStr)
	if err != nil {
		return 0, fmt.Errorf("failed to parse page count '%s' (qpdf): %w", countStr, err)
	}
	return count, nil
}

func getPageCountPdftk(pdfPath string) (int, error) {
	cmd := exec.Command("pdftk", pdfPath, "dump_data")
	output, err := cmd.Output()
	if err != nil {
		return 0, fmt.Errorf("failed to get page count for %s (pdftk): %w", pdfPath, err)
	}

	lines := strings.Split(string(output), "\n")
	for _, line := range lines {
		if strings.HasPrefix(line, "NumberOfPages:") {
			parts := strings.Split(line, ":")
			if len(parts) == 2 {
				countStr := strings.TrimSpace(parts[1])
				count, err := strconv.Atoi(countStr)
				if err == nil {
					return count, nil
				}
			}
		}
	}
	return 0, fmt.Errorf("failed to find NumberOfPages in pdftk output for %s", pdfPath)
}

func mergeWithQpdf(mergeFilePaths []string, rootEntry *types.TOCEntry, pageOffsets map[string]int) error {
	log.Println("--- Executing QPDF Merge/Outline Injection ---")

	outputDir := viper.GetString("output.dir")
	tempDocPath := filepath.Join(outputDir, "Master_Document_TEMP.pdf")
	finalDocPath := filepath.Join(outputDir, "Master_Document.pdf")
	outlineJsonPath := filepath.Join(outputDir, "outlines.json")

	var outlineEntries []types.QpdfOutlineEntry
	for _, childEntry := range rootEntry.Children {
		outlineEntries = append(outlineEntries, buildQpdfOutline(childEntry, pageOffsets))
	}

	outlineJSON, err := json.MarshalIndent(outlineEntries, "", "  ")
	if err != nil {
		return fmt.Errorf("failed to marshal QPDF outline JSON: %w", err)
	}
	if err := ioutil.WriteFile(outlineJsonPath, outlineJSON, 0644); err != nil {
		return fmt.Errorf("failed to write QPDF outline JSON file: %w", err)
	}
	log.Printf("   -> Wrote outline structure to %s", outlineJsonPath)

	qpdfMergeCmdArgs := []string{"--empty", "--pages"}
	qpdfMergeCmdArgs = append(qpdfMergeCmdArgs, mergeFilePaths...)
	qpdfMergeCmdArgs = append(qpdfMergeCmdArgs, "--", tempDocPath)

	mergeCmd := exec.Command("qpdf", qpdfMergeCmdArgs...)
	if output, err := mergeCmd.CombinedOutput(); err != nil {
		return fmt.Errorf("qpdf merge failed: %w, output: %s", err, output)
	}
	log.Printf("   -> Successfully merged documents into %s", tempDocPath)

	outlineCmd := exec.Command("qpdf", tempDocPath, "--add-json-outline="+outlineJsonPath, "--", finalDocPath)
	if _, err := outlineCmd.CombinedOutput(); err != nil {
		log.Printf("Warning: QPDF outline injection failed. This often means the qpdf version is too old. Error: %v", err)

		if err := os.Rename(tempDocPath, finalDocPath); err != nil {
			return fmt.Errorf("qpdf outline injection failed AND fallback rename failed: %w", err)
		}
		log.Printf("   -> Falling back: Saved merged document (without outlines) as %s", finalDocPath)
		os.Remove(outlineJsonPath)
		return nil
	}
	log.Printf("   -> Successfully injected outlines into %s", finalDocPath)

	os.Remove(tempDocPath)
	os.Remove(outlineJsonPath)

	return nil
}

func mergeWithPdftk(mergeFilePaths []string, rootEntry *types.TOCEntry, pageOffsets map[string]int) error {
	log.Println("--- Executing PDFtk Merge/Outline Injection ---")

	outputDir := viper.GetString("output.dir")
	tempDocPath := filepath.Join(outputDir, "Master_Document_TEMP.pdf")
	finalDocPath := filepath.Join(outputDir, "Master_Document.pdf")
	bookmarkFilePath := filepath.Join(outputDir, "bookmarks.txt")

	bookmarkEntries := buildPdftkBookmarks(rootEntry.Children, 1, pageOffsets)

	if err := writePdftkBookmarkFile(bookmarkEntries, bookmarkFilePath); err != nil {
		return fmt.Errorf("failed to write PDFtk bookmark file: %w", err)
	}
	log.Printf("   -> Wrote bookmark structure to %s", bookmarkFilePath)

	pdftkMergeCmdArgs := append(mergeFilePaths, "cat", "output", tempDocPath)

	mergeCmd := exec.Command("pdftk", pdftkMergeCmdArgs...)
	if output, err := mergeCmd.CombinedOutput(); err != nil {
		if strings.Contains(err.Error(), "executable file not found") {
			return fmt.Errorf("pdftk not found. Please ensure 'pdftk' is installed and in your PATH. Merge failed: %w", err)
		}
		return fmt.Errorf("pdftk merge failed: %w, output: %s", err, output)
	}
	log.Printf("   -> Successfully merged documents into %s", tempDocPath)

	pdftkUpdateCmdArgs := []string{
		tempDocPath,
		"update_info_utf8",
		bookmarkFilePath,
		"output",
		finalDocPath,
	}

	updateCmd := exec.Command("pdftk", pdftkUpdateCmdArgs...)
	if output, err := updateCmd.CombinedOutput(); err != nil {
		return fmt.Errorf("pdftk bookmark injection failed: %w, output: %s", err, output)
	}
	log.Printf("   -> Successfully injected outlines into %s", finalDocPath)

	os.Remove(tempDocPath)

	return nil
}

func buildQpdfOutline(entry *types.TOCEntry, pageOffsets map[string]int) types.QpdfOutlineEntry {
	outline := types.QpdfOutlineEntry{
		Title:       entry.Title,
		Destination: fmt.Sprintf("%d", pageOffsets[entry.PageID]),
	}

	for _, childEntry := range entry.Children {
		childOutline := buildQpdfOutline(childEntry, pageOffsets)
		outline.Children = append(outline.Children, childOutline)
	}

	return outline
}

func buildPdftkBookmarks(entries []*types.TOCEntry, level int, pageOffsets map[string]int) []types.PdftkBookmarkEntry {
	var bookmarks []types.PdftkBookmarkEntry

	for _, entry := range entries {
		page := pageOffsets[entry.PageID]
		if page == 0 {
			continue // Skip if the PDF was missing
		}

		bookmarks = append(bookmarks, types.PdftkBookmarkEntry{
			Level: level,
			Title: entry.Title,
			Page:  page,
		})

		if len(entry.Children) > 0 {
			childBookmarks := buildPdftkBookmarks(entry.Children, level+1, pageOffsets)
			bookmarks = append(bookmarks, childBookmarks...)
		}
	}
	return bookmarks
}

func writePdftkBookmarkFile(entries []types.PdftkBookmarkEntry, filePath string) error {
	var sb strings.Builder
	for _, entry := range entries {
		sb.WriteString(fmt.Sprintf("BookmarkBegin\n"))
		sb.WriteString(fmt.Sprintf("BookmarkTitle: %s\n", entry.Title))
		sb.WriteString(fmt.Sprintf("BookmarkLevel: %d\n", entry.Level))
		sb.WriteString(fmt.Sprintf("BookmarkPageNumber: %d\n", entry.Page))
	}
	return ioutil.WriteFile(filePath, []byte(sb.String()), 0644)
}
