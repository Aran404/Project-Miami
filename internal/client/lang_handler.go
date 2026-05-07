package client

import (
	"fmt"
	"math/rand"
	"sort"
	"strings"
)

func buildTagList(primaryTag string, pool []LanguageEntry, totalWeight float64, rng *rand.Rand) []string {
	numExtra := 1 + rng.Intn(4)
	seen := map[string]bool{primaryTag: true}
	tags := []string{primaryTag}

	baseLang := primaryTag
	if idx := strings.Index(primaryTag, "-"); idx != -1 {
		baseLang = primaryTag[:idx]
		if !seen[baseLang] {
			tags = append(tags, baseLang)
			seen[baseLang] = true
			numExtra--
		}
	}

	for i := 0; i < numExtra*3 && len(tags) < numExtra+2; i++ {
		candidate := weightedSample(pool, totalWeight, rng)
		if seen[candidate] {
			continue
		}
		tags = append(tags, candidate)
		seen[candidate] = true

		if idx := strings.Index(candidate, "-"); idx != -1 {
			base := candidate[:idx]
			if !seen[base] && rng.Float64() < 0.6 {
				tags = append(tags, base)
				seen[base] = true
			}
		}
	}

	if rng.Float64() < 0.02 {
		tags = append(tags, "*")
	}

	return tags
}

func GenerateLanguage(countryCode string) string {
	rng := rand.New(rand.NewSource(rand.Int63()))
	return GenerateLangageWithRand(countryCode, rng)
}

func GenerateLangageWithRand(countryCode string, rng *rand.Rand) string {
	code := strings.ToUpper(strings.TrimSpace(countryCode))
	pool, ok := countryLanguages[code]
	if !ok {
		pool = fallbackLanguages
	}

	totalWeight := 0.0
	for _, e := range pool {
		totalWeight += e.Weight
	}

	primaryTag := weightedSample(pool, totalWeight, rng)
	tags := buildTagList(primaryTag, pool, totalWeight, rng)
	type tagQ struct {
		tag string
		q   float64
	}
	tqs := make([]tagQ, len(tags))
	for i, tag := range tags {
		if tag == "*" {
			tqs[i] = tagQ{tag: "*", q: 0.001 + rng.Float64()*0.099}
		} else {
			tqs[i] = tagQ{tag: tag, q: normalDistributionQuality(i, len(tags), rng)}
		}
	}

	sort.SliceStable(tqs, func(i, j int) bool {
		return tqs[i].q > tqs[j].q
	})

	parts := make([]string, 0, len(tqs))
	for _, tq := range tqs {
		if tq.q >= 1.0 || (tq.tag == tqs[0].tag) {
			parts = append(parts, tq.tag)
		} else {
			parts = append(parts, fmt.Sprintf("%s;q=%.1g", tq.tag, tq.q))
		}
	}

	return strings.Join(parts, ",")
}
