package processor

import (
	"context"
	"encoding/json"
	"fmt"
	"io/ioutil"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/JohannesKaufmann/html-to-markdown/v2"
	"github.com/JohannesKaufmann/html-to-markdown/v2/converter"
	"github.com/cenkalti/backoff/v4"
	"github.com/gosimple/slug"
	pw "github.com/playwright-community/playwright-go"
	"github.com/spf13/viper"
	"github.com/blurayne/confluence-dumper/internal/api"
	"github.com/blurayne/confluence-dumper/internal/playwright"
	"github.com/blurayne/confluence-dumper/internal/types"
	"golang.org/x/sync/semaphore"
	"golang.org/x/time/rate"
)

type Processor struct {
	browser pw.Browser
}

func New() (*Processor, error) {
	if err := playwright.Init(); err != nil {
		return nil, fmt.Errorf("could not initialize playwright: %w", err)
	}
	return &Processor{
		browser: playwright.GetBrowser(),
	}, nil
}

func (p *Processor) Close() {
	playwright.Close()
}

func (p *Processor) GrabPages(spaceKey, pageID string) error {
	var startPageID string
	var err error

	if pageID != "" {
		startPageID = pageID
	} else {
		startPageID, err = api.GetPageIDFromTarget(spaceKey)
		if err != nil {
			return err
		}
	}

	if startPageID == "" {
		return fmt.Errorf("invalid starting page ID or key")
	}

	log.Printf("Starting Page ID=%s", startPageID)

	pagesCh := make(chan types.Page)
	var wg sync.WaitGroup

	client := &http.Client{}
	api.RetrievePages(client, startPageID, pagesCh, &wg)

	var processWg sync.WaitGroup
	go func() {
		for page := range pagesCh {
			processWg.Add(1)
			go func(page types.Page) {
				defer processWg.Done()

				operation := func() error {
					return p.processPage(page)
				}

				exponentialBackoff := backoff.NewExponentialBackOff()
				exponentialBackoff.MaxElapsedTime = 5 * time.Minute
				err := backoff.Retry(operation, exponentialBackoff)

				if err != nil {
					log.Printf("Error processing page %s after multiple retries: %v", page.ID, err)
				}
			}(page)
		}
	}()

	wg.Wait()
	close(pagesCh)
	processWg.Wait()

	return nil
}

func (p *Processor) processPage(page types.Page) error {
	var err error

	maxConcurrentBrowserPages := viper.GetInt("playwright.max_pages")
	pageSem := semaphore.NewWeighted(int64(maxConcurrentBrowserPages))

	pdfLimiter := rate.NewLimiter(4, 4)
	pdfLimiter.Wait(context.Background())

	outputDir := viper.GetString("output.dir")
	os.MkdirAll(outputDir, os.ModePerm)

	filenameBase := fmt.Sprintf("%s-%s", page.ID, slug.Make(page.Title))

	// Helper to check and write files
	writeFile := func(filePath string, data []byte) {
		if err = ioutil.WriteFile(filePath, data, 0644); err != nil {
			log.Printf("Error writing file %s: %v", filePath, err)
		}
	}

	// 1. Save HTML files (Storage and Export View)
	writeFile(filepath.Join(outputDir, filenameBase+".storage.html"), []byte(page.Body.Storage.Value))
	writeFile(filepath.Join(outputDir, filenameBase+".export.html"), []byte(page.Body.ExportView.Value))

	// 2. Dump HTML from the chromeless browser for the *live* rendered page
	liveHTMLPath := filepath.Join(outputDir, filenameBase+".live.html")

	if err := pageSem.Acquire(context.Background(), 1); err != nil {
		fmt.Printf("Failed to acquire semaphore: %v\n", err)
	}
	defer pageSem.Release(1)

	pwPage, err := p.browser.NewPage()
	if err != nil {
		return fmt.Errorf("could not init page for live HTML: %v", err)
	}
	defer pwPage.Close()

	token := viper.GetString("confluence.token")
	if err := pwPage.SetExtraHTTPHeaders(map[string]string{
		"Authorization": fmt.Sprintf("Bearer %s", token),
	}); err != nil {
		return err
	}

	confluenceBaseURL := viper.GetString("confluence.base_url")
	pwPage.SetDefaultTimeout((30 * time.Second).Seconds() * 1000)
	if _, err = pwPage.Goto(confluenceBaseURL + page.Links.WebUI); err != nil {
		return fmt.Errorf("could not navigate to page for live HTML: %v", err)
	}

	pwPage.WaitForLoadState(pw.PageWaitForLoadStateOptions{
		State:   pw.LoadStateNetworkidle,
		Timeout: pw.Float(60000), // 60 seconds
	})

	closeAuiMessage(pwPage)

	_, err = pwPage.AddStyleTag(pw.PageAddStyleTagOptions{
		Content: pw.String(".aui-message, .atlaskit-portal-container, ul.snp-bylines,  #footer { display: none !important; }"),
	})
	if err != nil {
		log.Printf("Warning: Failed to inject CSS to hide AUI messages for page %s: %v", page.ID, err)
	}

	if err := searchPageText(pwPage, page.Title); err != nil {
		log.Printf("Error searching text on page %s: %v", page.Title, err)
	}

	if err := saveLiveHtml(page, pwPage, liveHTMLPath); err != nil {
		log.Printf("Error saving live HTML for page %s: %v", page.ID, err)
	}

	// 3. Save Markdown
	mdPath := filepath.Join(outputDir, filenameBase+".md")
	overwriteAll := viper.GetBool("processor.overwrite_all")
	_, err = os.Stat(mdPath)
	if overwriteAll || os.IsNotExist(err) {
		var markdown string
		markdown, err = htmltomarkdown.ConvertString(
			page.Body.ExportView.Value,
			converter.WithDomain(confluenceBaseURL),
		)
		if err != nil {
			log.Printf("Error converting HTML to Markdown for page %s: %v", page.ID, err)
		} else {
			writeFile(mdPath, []byte(markdown))
		}
	}

	// 4. Save PDF (with retry logic)
	pdfPath := filepath.Join(outputDir, filenameBase+".pdf")
	operation := func() error {
		overwritePDF := viper.GetBool("processor.overwrite_pdf")
		if !overwritePDF {
			if _, err := os.Stat(pdfPath); err == nil {
				log.Printf("%s already exists, skipping PDF generation (use --overwrite-pdf to force)", pdfPath)
				return nil
			} else if !os.IsNotExist(err) {
				log.Printf("Error checking PDF file status %s: %v", pdfPath, err)
			}
		}

		err = savePdf(page, pwPage, pdfPath)
		if err != nil {
			return err
		}
		return nil
	}

	exponentialBackoff := backoff.NewExponentialBackOff()
	exponentialBackoff.MaxElapsedTime = 2 * time.Minute
	err = backoff.Retry(operation, exponentialBackoff)
	if err != nil {
		log.Fatalf("could not save PDF after %s: %v", exponentialBackoff.MaxElapsedTime, err)
	}

	// 5. Save Page JSON
	jsonFilename := getPageJsonFilename(page.ID)
	overwriteJSON := viper.GetBool("processor.overwrite_json")
	_, err = os.Stat(jsonFilename)
	if overwriteJSON || os.IsNotExist(err) {
		pageJSON, err := json.MarshalIndent(page, "", " ")
		if err != nil {
			return fmt.Errorf("error marshalling page %s to JSON: %v", page.ID, err)
		}
		if err = ioutil.WriteFile(jsonFilename, pageJSON, 0644); err != nil {
			return fmt.Errorf("error writing page JSON file %s: %v", jsonFilename, err)
		} else {
			log.Printf("Saved page JSON (metadata cache): %s", jsonFilename)
		}
	}
	return nil
}

func saveLiveHtml(page types.Page, p pw.Page, htmlFilepath string) error {
	htmlContent, err := p.Content()
	if err != nil {
		return fmt.Errorf("could not get page content: %v", err)
	}

	if err := ioutil.WriteFile(htmlFilepath, []byte(htmlContent), 0644); err != nil {
		return fmt.Errorf("error writing live HTML file %s: %v", htmlFilepath, err)
	}
	log.Printf("Saved live rendered HTML: %s", htmlFilepath)
	return nil
}

func searchPageText(p pw.Page, pageTitle string) error {
	findString := viper.GetString("processor.find_string")
	findRegex := viper.GetString("processor.find_regex")

	if findString == "" && findRegex == "" {
		return nil // No search requested
	}

	content, err := p.InnerText("body")
	if err != nil {
		return fmt.Errorf("failed to get inner text: %v", err)
	}

	found := false
	var logMsg string

	if findString != "" {
		if strings.Contains(content, findString) {
			found = true
			logMsg = fmt.Sprintf("Page '%s' (ID: %s) MATCHED plain text: '%s'", pageTitle, filepath.Base(p.URL()), findString)
		}
	} else if findRegex != "" {
		r, err := regexp.Compile(findRegex)
		if err != nil {
			return fmt.Errorf("invalid regex pattern '%s': %v", findRegex, err)
		}
		if r.MatchString(content) {
			found = true
			logMsg = fmt.Sprintf("Page '%s' (ID: %s) MATCHED regex: '%s'", pageTitle, filepath.Base(p.URL()), findRegex)
		}
	}

	if found {
		log.Println(logMsg)
	}

	return nil
}

func savePdf(page types.Page, p pw.Page, pdfFilepath string) error {
	_, err := p.PDF(pw.PagePdfOptions{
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
		return fmt.Errorf("could not create PDF for page %s: %v", page.ID, err)
	}
	log.Printf("Generated PDF: %s", pdfFilepath)
	return nil
}

func getPageJsonFilename(pageID string) string {
	outputDir := viper.GetString("output.dir")
	return filepath.Join(outputDir, pageID+".page.json")
}

func closeAuiMessage(page pw.Page) {
	selector := "button:not(.done-by-playwright)[aria-label*=Close i]"

	for {
		closeButtonLocator := page.Locator(selector, pw.PageLocatorOptions{
			HasNot: page.Locator(":disabled"),
		}).First()

		count, err := closeButtonLocator.Count()
		if err != nil {
			log.Printf("error counting close buttons: %v", err)
			return
		}

		if count == 0 {
			break
		}

		handle, err := closeButtonLocator.ElementHandle()
		if err != nil {
			time.Sleep(100 * time.Millisecond)
			continue
		}
		_, _ = handle.Evaluate("el => el.classList.add('done-by-playwright')", nil)

		clickErr := closeButtonLocator.Click(pw.LocatorClickOptions{
			Timeout: pw.Float(5000),
		})
		if clickErr != nil {
			time.Sleep(100 * time.Millisecond)
			continue
		}
	}
}
