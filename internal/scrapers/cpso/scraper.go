package cpso

import (
	"encoding/json"
	"fmt"
	"os"
	"sync"

	"github.com/Aran404/aura-streamer/internal/client"
	"github.com/Aran404/aura-streamer/internal/utils"
)

type Client struct {
	firstNames   []string
	cities       []string
	specialities []string
	allData      []map[string]any
	proxies      *utils.Iterator

	mu      sync.Mutex
	sem     chan struct{}
	outFile *os.File
}

func NewScraper(proxies *utils.Iterator, maxWorkers int, outputFilePath string) (*Client, error) {
	file, err := os.OpenFile(outputFilePath, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0644)
	if err != nil {
		return nil, fmt.Errorf("failed to open output file: %w", err)
	}

	c := &Client{
		proxies: proxies,
		sem:     make(chan struct{}, maxWorkers),
		outFile: file,
	}
	c.firstNames = utils.ReadLines("data/first_names.txt")
	c.specialities = utils.ReadLines("data/specialities.txt")
	c.cities = utils.ReadLines("data/cities.txt")
	return c, nil
}

func (c *Client) Close() error {
	if c.outFile != nil {
		return c.outFile.Close()
	}
	return nil
}

func (c *Client) ProcessScrape() ([]map[string]any, error) {
	var wg sync.WaitGroup

	for _, name := range c.firstNames {
		wg.Add(1)
		go func(n string) {
			defer wg.Done()
			c.scrapeByName(n, &wg)
		}(name)
	}

	wg.Wait()
	return c.allData, nil
}

func (c *Client) scrapeByName(name string, wg *sync.WaitGroup) {
	info, err := c.Scrape(map[string]string{"firstName": name})
	if err != nil {
		fmt.Printf("Error scraping name %s: %v\n", name, err)
		return
	}

	if totalCount, ok := info["totalcount"].(float64); ok && totalCount == -1 {
		for _, city := range c.cities {
			wg.Add(1)
			go func(cty string) {
				defer wg.Done()
				c.scrapeByCity(name, cty, wg)
			}(city)
		}
	}
}

func (c *Client) scrapeByCity(name, city string, wg *sync.WaitGroup) {
	info, err := c.Scrape(map[string]string{"firstName": name, "city": city})
	if err != nil {
		fmt.Printf("Error scraping %s in %s: %v\n", name, city, err)
		return
	}

	if totalCount, ok := info["totalcount"].(float64); ok && totalCount == -1 {
		for _, speciality := range c.specialities {
			wg.Add(1)
			go func(spec string) {
				defer wg.Done()
				c.scrapeBySpeciality(name, city, spec)
			}(speciality)
		}
	}
}

func (c *Client) scrapeBySpeciality(name, city, speciality string) {
	_, err := c.Scrape(map[string]string{
		"firstName":  name,
		"city":       city,
		"speciality": speciality,
	})
	if err != nil {
		fmt.Printf("Error scraping %s in %s (%s): %v\n", name, city, speciality, err)
	}
}

func (c *Client) Scrape(params map[string]string) (map[string]any, error) {
	c.sem <- struct{}{}
	defer func() { <-c.sem }() 

	proxy := c.proxies.Next()
	hclient := client.NewClient(client.RandomBrowserSpecs("CA"), proxy)

	url := `https://register.cpso.on.ca/Get-Search-Results/`
	headers := map[string]string{
		`accept`:             `*/*`,
		`accept-language`:    `en-US,en;q=0.9`,
		`content-type`:       `application/x-www-form-urlencoded; charset=UTF-8`,
		`origin`:             `https://register.cpso.on.ca`,
		`priority`:           `u=1, i`,
		`referer`:            `https://register.cpso.on.ca/Search-Results/`,
		`sec-ch-ua`:          `"Google Chrome";v="147", "Not.A/Brand";v="8", "Chromium";v="147"`,
		`sec-ch-ua-mobile`:   `?0`,
		`sec-ch-ua-platform`: `"Windows"`,
		`sec-fetch-dest`:     `empty`,
		`sec-fetch-mode`:     `cors`,
		`sec-fetch-site`:     `same-origin`,
		`user-agent`:         `Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/147.0.0.0 Safari/537.36`,
		`x-requested-with`:   `XMLHttpRequest`,
	}

	data := map[string]string{
		`cbx-includeinactive`:         `on`,
		`cbx-includeinactive-20years`: `on`,
		`doctorType`:                  `Any`,
		`LanguagesSelected`:           `ENGLISH`,
	}

	if v, ok := params["firstName"]; ok {
		data["firstName"] = v
	}
	if v, ok := params["city"]; ok {
		data["city"] = v
	}
	if v, ok := params["speciality"]; ok {
		if v == "Family Doctor" {
			data["doctorType"] = "Family Doctor"
		} else {
			data["doctorType"] = "Specialist"
		}
		data["SpecialistType"] = v
	}

	rawData := utils.EncodeMap(data, []string{
		"cbx-includeinactive", "cbx-includeinactive-20years",
		"doctorType", "LanguagesSelected", "firstName", "city", "SpecialistType",
	})

	r, err := hclient.Request("POST", url, &client.RequestProperties{
		Headers: headers,
		Body:    []byte(rawData),
	})
	if err != nil {
		return nil, err
	}

	if r.Status.Fail() {
		return nil, fmt.Errorf("could not get results, Status Code: %v", r.Status)
	}

	m, err := r.Response.Map()
	if err != nil {
		return nil, err
	}

	if rawResults, ok := m["results"].([]any); ok {
		var results []map[string]any
		for _, item := range rawResults {
			if resMap, ok := item.(map[string]any); ok {
				results = append(results, resMap)
			}
		}

		if len(results) > 0 {
			utils.LogInfo(utils.GetStackTrace(), "Successfully Scraped %v results [%v] (%v)", len(results), len(c.allData), params["firstName"])
			c.mu.Lock()
			defer c.mu.Unlock()

			c.allData = append(c.allData, results...)

			for _, res := range results {
				jsonData, err := json.Marshal(res)
				if err == nil {
					c.outFile.Write(jsonData)
					c.outFile.WriteString("\n")
				}
			}
		}
	}

	return m, nil
}
