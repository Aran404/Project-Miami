package scrapers

type Scraper interface {
	Scrape(additional ...map[string]string) (map[string]any, error)
	ProcessScrape() ([]map[string]any, error)
}
