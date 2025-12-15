package playwright

import (
	"log"

	"github.com/playwright-community/playwright-go"
	"github.com/spf13/viper"
)

var (
	pw      *playwright.Playwright
	browser playwright.Browser
)

func Init() error {
	var err error

	if browser != nil {
		return nil
	}
	pw, err = playwright.Run()
	if err != nil {
		return err
	}

	headless := viper.GetBool("playwright.headless")
	browser, err = pw.Chromium.Launch(playwright.BrowserTypeLaunchOptions{
		Headless: playwright.Bool(headless),
	})
	if err != nil {
		return err
	}
	return nil
}

func GetBrowser() playwright.Browser {
	return browser
}

func Close() {
	if browser != nil {
		if err := browser.Close(); err != nil {
			log.Printf("could not close browser: %v", err)
		}
	}
	if pw != nil {
		if err := pw.Stop(); err != nil {
			log.Printf("could not stop playwright: %v", err)
		}
	}
}
