package client

import (
	"fmt"
	"math"
	"math/rand"
	"strings"
	"time"

	"github.com/bogdanfinn/tls-client/profiles"
)

var MappedTLSClients = map[string]profiles.ClientProfile{
	"chrome_120":  profiles.Chrome_120,
	"chrome_131":  profiles.Chrome_131,
	"chrome_124":  profiles.Chrome_124,
	"chrome_133":  profiles.Chrome_133,
	"chrome_144":  profiles.Chrome_144,
	"chrome_146":  profiles.Chrome_146,
	"firefox_120": profiles.Firefox_120,
	"firefox_123": profiles.Firefox_123,
	"firefox_132": profiles.Firefox_132,
	"firefox_133": profiles.Firefox_133,
	"firefox_135": profiles.Firefox_135,
	"firefox_147": profiles.Firefox_147,
}

var builtinHeaderOrders = map[string][]string{
	"firefox_h1": {
		"Host",
		"User-Agent",
		"Accept",
		"Accept-Language",
		"Accept-Encoding",
		"content-type",
		"sentry-trace",
		"Referer",
		"Content-Length",
		"baggage",
		"Upgrade-Insecure-Requests",
		"app-platform",
		"Origin",
		"client-token",
		"spotify-app-version",
		"Sec-Fetch-Dest",
		"Connection",
		"Cookie",
		"Sec-Fetch-Mode",
		"Sec-Fetch-User",
		"Sec-Fetch-Site",
		"Priority",
		"TE",
		"authorization",
	},
	"firefox_h2": {
		"host",
		"user-agent",
		"accept",
		"accept-language",
		"accept-encoding",
		"referer",
		"authorization",
		"sentry-trace",
		"app-platform",
		"spotify-app-version",
		"baggage",
		"content-type",
		"client-token",
		"content-length",
		"origin",
		"alt-used",
		"connection",
		"cookie",
		"upgrade-insecure-requests",
		"sec-fetch-dest",
		"sec-fetch-mode",
		"sec-fetch-site",
		"sec-fetch-user",
		"priority",
		"te",
	},
	"chrome_h1": {
		"Accept",
		"Accept-Encoding",
		"Accept-Language",
		"Connection",
		"Content-Length",
		"Host",
		"Origin",
		"Referer",
		"Sec-Fetch-Dest",
		"Sec-Fetch-Mode",
		"Sec-Fetch-Site",
		"Sec-Fetch-User",
		"Upgrade-Insecure-Requests",
		"User-Agent",
		"baggage",
		"app-platform",
		"client-token",
		"content-type",
		"X-CSRF-Token",
		"sec-ch-ua",
		"sec-ch-ua-mobile",
		"sec-ch-ua-platform",
		"sentry-trace",
		"x-client-id",
		"spotify-app-version",
	},
	"chrome_h2": {
		"accept",
		"accept-encoding",
		"accept-language",
		"app-platform",
		"baggage",
		"content-length",
		"client-token",
		"content-type",
		"origin",
		"priority",
		"referer",
		"sec-ch-ua",
		"sec-ch-ua-mobile",
		"sec-ch-ua-platform",
		"sec-fetch-user",
		"sec-fetch-dest",
		"upgrade-insecure-requests",
		"sec-fetch-mode",
		"sentry-trace",
		"sec-fetch-site",
		"user-agent",
		"x-csrf-token",
		"spotify-app-version",
		"x-client-id",
	},
	"edge_h1": {
		"Accept",
		"Accept-Encoding",
		"Accept-Language",
		"Connection",
		"Content-Length",
		"Host",
		"Origin",
		"Referer",
		"Sec-Fetch-Dest",
		"Sec-Fetch-Mode",
		"Sec-Fetch-Site",
		"Sec-Fetch-User",
		"Upgrade-Insecure-Requests",
		"User-Agent",
		"baggage",
		"app-platform",
		"client-token",
		"content-type",
		"X-CSRF-Token",
		"sec-ch-ua",
		"sec-ch-ua-mobile",
		"sec-ch-ua-platform",
		"sentry-trace",
		"x-client-id",
		"spotify-app-version",
	},
	"edge_h2": {
		"accept",
		"accept-encoding",
		"accept-language",
		"app-platform",
		"baggage",
		"content-length",
		"client-token",
		"content-type",
		"origin",
		"priority",
		"referer",
		"sec-ch-ua",
		"sec-ch-ua-mobile",
		"sec-ch-ua-platform",
		"sec-fetch-user",
		"sec-fetch-dest",
		"upgrade-insecure-requests",
		"sec-fetch-mode",
		"sentry-trace",
		"sec-fetch-site",
		"user-agent",
		"x-csrf-token",
		"spotify-app-version",
		"x-client-id",
	},
}

func buildSecChUa(browser string, majorVersion int) string {
	greaseBrands := []string{
		"Not A(Brand", "Not;A=Brand", "Not_A Brand", "Not-A.Brand",
		"Not?A_Brand", "Not=A?Brand", "Not(A:Brand", "Not.A/Brand",
		"Not/A)Brand", "Not:A-Brand", "Not)A;Brand", ";Not A Brand",
		" Not A;Brand", " Not;A Brand",
	}
	greaseVersions := []int{8, 99, 24}

	greaseBrand := greaseBrands[majorVersion%len(greaseBrands)]
	greaseV := greaseVersions[majorVersion%len(greaseVersions)]

	grease := fmt.Sprintf(`"%s";v="%d"`, greaseBrand, greaseV)
	chromium := fmt.Sprintf(`"Chromium";v="%d"`, majorVersion)

	var named string
	if browser == "edge" {
		named = fmt.Sprintf(`"Microsoft Edge";v="%d"`, majorVersion)
	} else {
		named = fmt.Sprintf(`"Google Chrome";v="%d"`, majorVersion)
	}

	permutations := []int{
		0, 1, 2,
		0, 2, 1,
		1, 0, 2,
		1, 2, 0,
		2, 0, 1,
		2, 1, 0,
	}

	permutationIdx := majorVersion % 6

	components := []string{grease, chromium, named}
	result := make([]string, 3)

	result[permutations[permutationIdx*3]] = components[0]
	result[permutations[permutationIdx*3+1]] = components[1]
	result[permutations[permutationIdx*3+2]] = components[2]

	return strings.Join(result, ", ")
}

func sampleWeighted[T any](items []T, weight func(T) float64) T {
	total := 0.0
	for _, item := range items {
		total += weight(item)
	}
	r := rng.Float64() * total
	cum := 0.0
	for _, item := range items {
		cum += weight(item)
		if r <= cum {
			return item
		}
	}
	return items[len(items)-1]
}

func sampleWeightedSlice[T any](items [][]T, weights []float64) []T {
	total := 0.0
	for _, w := range weights {
		total += w
	}
	r := rng.Float64() * total
	cum := 0.0
	for i, w := range weights {
		cum += w
		if r <= cum {
			return items[i]
		}
	}
	return items[len(items)-1]
}

func weightedSample(entries []LanguageEntry, totalWeight float64, rng *rand.Rand) string {
	r := rng.Float64() * totalWeight
	cumulative := 0.0
	for _, e := range entries {
		cumulative += e.Weight
		if r <= cumulative {
			return e.Tag
		}
	}
	return entries[len(entries)-1].Tag
}

func normalDistributionQuality(rank int, totalTags int, rng *rand.Rand) float64 {
	if rank == 0 {
		return 1.0
	}

	mean := 1.0 - (float64(rank)/float64(totalTags))*0.85
	stddev := 0.06 + float64(rank)*0.015

	u1 := rng.Float64()
	u2 := rng.Float64()
	z := math.Sqrt(-2.0*math.Log(u1+1e-10)) * math.Cos(2*math.Pi*u2)
	q := mean + stddev*z

	if q < 0.001 {
		q = 0.001
	}
	if q > 0.999 {
		q = 0.999
	}

	if rng.Float64() < 0.75 {
		q = math.Round(q*10) / 10
	} else {
		q = math.Round(q*1000) / 1000
	}
	return q
}

func (c *HttpClient) initJitter() {
	if !Config.Stealth.EnableJitters || len(Config.Stealth.JitterRangeMs) < 2 {
		return
	}
	lo := Config.Stealth.JitterRangeMs[0]
	hi := Config.Stealth.JitterRangeMs[len(Config.Stealth.JitterRangeMs)-1]

	mid := lo + (hi-lo)/3
	top := lo + 2*(hi-lo)/3
	c.jitterBaselineMs = mid + rand.Intn(top-mid+1)
	c.jitterOutlierProb = 0.05 + rand.Float64()*0.15
	c.jitterVariancePct = 10 + rand.Intn(16)
	c.jitterNextDrift = 10 + rand.Intn(20)
}

func (c *HttpClient) addJitter() {
	if !Config.Stealth.EnableJitters {
		return
	}

	if c.jitterBaselineMs <= 0 {
		c.initJitter()
	}

	lo := Config.Stealth.JitterRangeMs[0]
	hi := Config.Stealth.JitterRangeMs[len(Config.Stealth.JitterRangeMs)-1]

	c.jitterReqCount++
	if c.jitterReqCount >= c.jitterNextDrift {
		drift := c.jitterBaselineMs * (2 + rand.Intn(4)) / 100
		if rand.Intn(2) == 0 {
			drift = -drift
		}
		c.jitterBaselineMs = max(lo, min(hi, c.jitterBaselineMs+drift))
		c.jitterReqCount = 0
		c.jitterNextDrift = 10 + rand.Intn(20)
	}

	var delay int
	if rand.Float64() < c.jitterOutlierProb {
		lowCeiling := max(lo, c.jitterBaselineMs/2)
		highFloor := min(hi, c.jitterBaselineMs*2)

		if rand.Intn(2) == 0 && lowCeiling > lo {
			delay = lo + rand.Intn(lowCeiling-lo+1)
		} else if highFloor < hi {
			delay = highFloor + rand.Intn(hi-highFloor+1)
		} else {
			delay = hi
		}
	} else {
		variance := max(1, c.jitterBaselineMs*c.jitterVariancePct/100)
		sum := 0
		for range 4 {
			sum += rand.Intn(2*variance + 1)
		}
		delay = c.jitterBaselineMs - variance + sum/4
		delay = max(lo, min(hi, delay))
	}

	time.Sleep(time.Duration(delay) * time.Millisecond)
}
