package main

import (
	"fmt"

	"github.com/Aran404/aura-streamer/internal/scrapers/cpso"
	"github.com/Aran404/aura-streamer/internal/utils"
)

func main() {
	proxies := utils.NewFromFile("proxies.txt")
	scraper, err := cpso.NewScraper(proxies, 20, "cpso.txt")
	if err != nil {
		utils.LogError(utils.GetStackTrace(), "could not create scraper: %v", err)
		return
	}
	defer scraper.Close()

	data, err := scraper.ProcessScrape()
	if err != nil {
		utils.LogError(utils.GetStackTrace(), "could not process scrape: %v", err)
		return
	}
	fmt.Println(len(data))
}
