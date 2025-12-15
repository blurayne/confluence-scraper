package api

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"net/url"
	"strconv"
	"sync"

	"github.com/spf13/viper"
	"github.com/blurayne/confluence-dumper/internal/types"
	"golang.org/x/time/rate"
)

var (
	requestLimiter *rate.Limiter
)

func GetPageIDFromTarget(target string) (string, error) {
	if _, err := strconv.Atoi(target); err == nil {
		// The target is a number, assume it's a page ID
		return target, nil
	}
	// Assume it's a space key
	return getPageIDFromSpaceKey(target)
}

func getPageIDFromSpaceKey(spaceKey string) (string, error) {
	confluenceBaseURL := viper.GetString("confluence.base_url")
	token := viper.GetString("confluence.token")

	// Construct the API URL for searching pages by URL
	apiURL := fmt.Sprintf("%s/rest/api/space/%s?expand=homepage", confluenceBaseURL, url.QueryEscape(spaceKey))

	req, _ := http.NewRequest("GET", apiURL, nil)
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Authorization", "Bearer "+token)

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return "", fmt.Errorf("error getting space: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusOK {
		var space types.Space
		json.NewDecoder(resp.Body).Decode(&space)
		// log.Printf("%s", space.Homepage.ID)
		return space.Homepage.ID, nil
	}

	return "", fmt.Errorf("could not get space homepage for key: %s", spaceKey)
}

func RetrievePages(client *http.Client, pageID string, pagesCh chan<- types.Page, wg *sync.WaitGroup) {
	apiRequestsPerSecond := viper.GetInt("confluence.api_rps")
	maxConcurrentApiThreads := viper.GetInt("confluence.api_threads")
	if requestLimiter == nil {
		requestLimiter = rate.NewLimiter(rate.Limit(apiRequestsPerSecond), maxConcurrentApiThreads)
	}

	wg.Add(1)
	go retrievePagesRecursive(client, pageID, pagesCh, wg)
}

func retrievePagesRecursive(client *http.Client, pageID string, pagesCh chan<- types.Page, wg *sync.WaitGroup) {
	defer wg.Done()

	confluenceBaseURL := viper.GetString("confluence.base_url")
	token := viper.GetString("confluence.token")
	specificPageID := viper.GetString("processor.page_id")

	url := fmt.Sprintf("%s/rest/api/content/%s", confluenceBaseURL, pageID)

	req, _ := http.NewRequest("GET", url, nil)
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Authorization", "Bearer "+token)
	query := req.URL.Query()

	const baseExpand = "body.storage,ancestors,body.anonymous_export_view,body.styled_view,body.export_view,author"

	// Only expand children if not in single page mode
	if specificPageID == "" {
		query.Set("expand", baseExpand+",children.page") // Add children.page for recursion
	} else {
		query.Set("expand", baseExpand) // Base expansion for single page mode
	}
	req.URL.RawQuery = query.Encode()
	requestLimiter.Wait(context.Background())

	log.Printf("Requesting %s", req.URL)

	resp, err := client.Do(req)
	if err != nil {
		log.Printf("Error retrieving pages: %v\n", err)
		return
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		log.Printf("API request failed for %s with status: %d", url, resp.StatusCode)
		return
	}

	var page types.Page
	if err := json.NewDecoder(resp.Body).Decode(&page); err != nil {
		log.Printf("Error decoding API response for %s: %v", url, err)
		return
	}

	if page.Type == "page" {
		pagesCh <- page
	}

	// Recursively process children using the page struct (either cached or fetched)
	if specificPageID == "" {
		for _, child := range page.Children.Page.Results {
			wg.Add(1)
			go func(childID string, title string) {
				log.Printf("Queuing #%s: %s ", childID, title)
				retrievePagesRecursive(client, childID, pagesCh, wg)
			}(child.ID, child.Title)
		}
	}
}