package client

import (
	"encoding/json"
	"fmt"
	"math"
	"math/rand"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/Aran404/aura-streamer/internal/utils"
	"github.com/bogdanfinn/tls-client/profiles"
)

var rng = rand.New(rand.NewSource(time.Now().UnixNano()))

type platformSpec struct {
	secCHUAPlatform string

	uaFragment string
	weight     float64
}

var desktopPlatforms = []*platformSpec{
	{`"Windows"`, "Windows NT 10.0; Win64; x64", 0.750},
	{`"macOS"`, "Macintosh; Intel Mac OS X 10_15_7", 0.245},
	{`"Linux"`, "X11; Linux x86_64", 0.005},
}

func samplePlatform(platform ...string) platformSpec {
	if len(platform) > 0 && platform[0] != "" {
		for _, p := range desktopPlatforms {
			rawPlatform := strings.ReplaceAll(p.secCHUAPlatform, `"`, ``)
			if strings.EqualFold(rawPlatform, platform[0]) {
				return *p
			}
		}
	}

	for _, p := range desktopPlatforms {
		if !utils.ArrayContains(Config.Stealth.Os, strings.ReplaceAll(p.secCHUAPlatform, `"`, ``)) {
			p.weight = 0
		}
	}

	ps := sampleWeighted(desktopPlatforms, func(p *platformSpec) float64 { return p.weight })
	return *ps
}

type versionRange struct {
	mean, stddev float64
	min, max     int
}

var (
	chromeVersionRange  = versionRange{143, 4.5, 120, 146}
	firefoxVersionRange = versionRange{141, 4.0, 120, 147}
	edgeVersionRange    = versionRange{143, 4.5, 120, 146}
)

func sampleVersion(vr versionRange) int {
	u1, u2 := rng.Float64(), rng.Float64()
	z := math.Sqrt(-2.0*math.Log(u1+1e-10)) * math.Cos(2*math.Pi*u2)
	v := int(math.Round(vr.mean + vr.stddev*z))
	if v < vr.min {
		v = vr.min
	}
	if v > vr.max {
		v = vr.max
	}
	return v
}

func randomTLSClient(browser string, refVersion int) (*profiles.ClientProfile, int) {
	lookupBrowser := browser
	if lookupBrowser == "edge" {
		lookupBrowser = "chrome"
	}

	type candidate struct {
		profile *profiles.ClientProfile
		version int
	}
	var eligible []candidate

	for name, v := range MappedTLSClients {
		if !strings.HasPrefix(name, lookupBrowser) || strings.Count(name, "_") != 1 {
			continue
		}

		if len(v.GetSettings()) == 0 {
			continue
		}
		parts := strings.Split(name, "_")
		ver, err := strconv.Atoi(parts[len(parts)-1])
		if err != nil {
			continue
		}
		cp := v
		eligible = append(eligible, candidate{&cp, ver})
	}

	if len(eligible) == 0 {
		utils.LogError(utils.GetStackTrace(), "no H/2 TLS profiles found for browser %q", browser)
		return nil, 0
	}

	if refVersion > 0 {
		sort.Slice(eligible, func(i, j int) bool { return eligible[i].version < eligible[j].version })
		for _, c := range eligible {
			if c.version == refVersion {
				return c.profile, c.version
			}
		}
		for _, c := range eligible {
			if c.version >= refVersion {
				return c.profile, c.version
			}
		}
	}

	c := eligible[rng.Intn(len(eligible))]
	return c.profile, c.version
}

func buildChromeUA(version int, p platformSpec) string {
	return fmt.Sprintf(
		"Mozilla/5.0 (%s) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/%d.0.0.0 Safari/537.36",
		p.uaFragment, version,
	)
}

func buildEdgeUA(version int, p platformSpec) string {
	return fmt.Sprintf(
		"Mozilla/5.0 (%s) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/%d.0.0.0 Safari/537.36 Edg/%d.0.0.0",
		p.uaFragment, version, version,
	)
}

func buildFirefoxUA(version int, p platformSpec) string {
	switch p.secCHUAPlatform {
	case `"macOS"`:
		return fmt.Sprintf(
			"Mozilla/5.0 (Macintosh; Intel Mac OS X 10.15; rv:%d.0) Gecko/20100101 Firefox/%d.0",
			version, version,
		)
	case `"Linux"`:
		flavours := []string{
			"X11; Ubuntu; Linux x86_64",
			"X11; Linux x86_64",
			"X11; Fedora; Linux x86_64",
		}
		return fmt.Sprintf(
			"Mozilla/5.0 (%s; rv:%d.0) Gecko/20100101 Firefox/%d.0",
			flavours[rng.Intn(len(flavours))], version, version,
		)
	default:
		return fmt.Sprintf(
			"Mozilla/5.0 (Windows NT 10.0; Win64; x64; rv:%d.0) Gecko/20100101 Firefox/%d.0",
			version, version,
		)
	}
}

func acceptHeaderForBrowser(browser string) string {
	if browser == "firefox" {
		return "text/html,application/xhtml+xml,application/xml;q=0.9,image/avif,image/webp,*/*;q=0.8"
	}

	return "text/html,application/xhtml+xml,application/xml;q=0.9,image/avif,image/webp,image/apng,*/*;q=0.8,application/signed-exchange;v=b3;q=0.7"
}

func sampleCacheControl() string {
	switch r := rng.Float64(); {
	case r < 0.60:
		return "max-age=0"
	case r < 0.70:
		return "no-cache"
	default:
		return ""
	}
}

var RegisterTrueHeaderOrders = map[string][]string{}

func init() {
	for k, v := range builtinHeaderOrders {
		if existing, ok := RegisterTrueHeaderOrders[k]; !ok || len(existing) == 0 {
			RegisterTrueHeaderOrders[k] = v
		}
	}
}

func headerOrderFor(browser string) []string {
	key := browser + "_h2"
	if order, ok := RegisterTrueHeaderOrders[key]; ok && len(order) > 0 {
		return order
	}
	return nil
}

func ChromeSpecs(countryCode string, extras ...*ExtraParams) *BrowserSpecs {
	var extra *ExtraParams
	if len(extras) > 0 {
		extra = extras[0]
	}

	version := sampleVersion(chromeVersionRange)
	if extra != nil && extra.Version > 0 {
		version = extra.Version
	}

	profile, profileVersion := randomTLSClient("chrome", version)
	if profileVersion > 0 {
		version = profileVersion
	}

	platform := samplePlatform()
	if extra != nil {
		platform = samplePlatform(extra.Platform)
	}

	ua := buildChromeUA(version, platform)
	cc := sampleCacheControl()

	invariant := map[string]string{
		"user-agent":         ua,
		"accept-language":    GenerateLanguage(countryCode),
		"sec-ch-ua":          buildSecChUa("chrome", version),
		"sec-ch-ua-mobile":   "?0",
		"sec-ch-ua-platform": platform.secCHUAPlatform,
		"accept-encoding":    "gzip, deflate, br, zstd",
	}

	base := map[string]string{
		"accept":         acceptHeaderForBrowser("chrome"),
		"sec-fetch-dest": "empty",
		"sec-fetch-mode": "cors",
		"sec-fetch-site": "same-origin",
		"priority":       "u=1, i",
	}
	if cc != "" {
		base["cache-control"] = cc
	}

	return &BrowserSpecs{
		BrowserProfile:      profile,
		UserAgent:           ua,
		Identifier:          "chrome_" + strconv.Itoa(version),
		OS:                  platform.secCHUAPlatform,
		BrowserName:         "chrome",
		BrowserMajorVersion: version,
		InvariantHeaders:    invariant,
		BaseHeaders:         base,
		CountryCode:         countryCode,
		ForbiddenHeaders:    nil,
		MasterHeaderOrder:   headerOrderFor("chrome"),
	}
}

func FirefoxSpecs(countryCode string, extras ...*ExtraParams) *BrowserSpecs {
	var extra *ExtraParams
	if len(extras) > 0 {
		extra = extras[0]
	}

	version := sampleVersion(firefoxVersionRange)
	if extra != nil && extra.Version > 0 {
		version = extra.Version
	}

	profile, profileVersion := randomTLSClient("firefox", version)
	if profileVersion > 0 {
		version = profileVersion
	}

	platform := samplePlatform()
	if extra != nil {
		platform = samplePlatform(extra.Platform)
	}
	ua := buildFirefoxUA(version, platform)

	invariant := map[string]string{
		"user-agent":      ua,
		"accept-encoding": "gzip, deflate, br, zstd",
		"accept-language": GenerateLanguage(countryCode),
	}

	base := map[string]string{
		"accept":         acceptHeaderForBrowser("firefox"),
		"sec-fetch-dest": "empty",
		"sec-fetch-mode": "cors",
		"sec-fetch-site": "same-origin",
	}

	if utils.RandomBoolWithProb(0.33) {
		base["te"] = "trailers"
	}

	return &BrowserSpecs{
		BrowserProfile:      profile,
		UserAgent:           ua,
		Identifier:          "firefox_" + strconv.Itoa(version),
		OS:                  platform.secCHUAPlatform,
		BrowserName:         "firefox",
		BrowserMajorVersion: version,
		InvariantHeaders:    invariant,
		BaseHeaders:         base,
		CountryCode:         countryCode,

		ForbiddenHeaders: []string{
			"sec-ch-ua",
			"sec-ch-ua-mobile",
			"sec-ch-ua-platform",
			"sec-ch-ua-full-version",
			"sec-ch-ua-full-version-list",
			"sec-ch-ua-arch",
			"sec-ch-ua-bitness",
			"sec-ch-ua-model",
			"sec-ch-ua-wow64",
		},
		MasterHeaderOrder: headerOrderFor("firefox"),
	}
}

func EdgeSpecs(countryCode string, extras ...*ExtraParams) *BrowserSpecs {
	var extra *ExtraParams
	if len(extras) > 0 {
		extra = extras[0]
	}

	version := sampleVersion(edgeVersionRange)
	if extra != nil && extra.Version > 0 {
		version = extra.Version
	}

	profile, profileVersion := randomTLSClient("chrome", version)
	if profileVersion > 0 {
		version = profileVersion
	}

	platform := samplePlatform()
	if extra != nil {
		platform = samplePlatform(extra.Platform)
	}
	ua := buildEdgeUA(version, platform)
	cc := sampleCacheControl()

	invariant := map[string]string{
		"user-agent":         ua,
		"sec-ch-ua":          buildSecChUa("edge", version),
		"sec-ch-ua-mobile":   "?0",
		"sec-ch-ua-platform": platform.secCHUAPlatform,
		"accept-encoding":    "gzip, deflate, br, zstd",
		"accept-language":    GenerateLanguage(countryCode),
	}

	base := map[string]string{
		"accept":         acceptHeaderForBrowser("edge"),
		"sec-fetch-dest": "empty",
		"sec-fetch-mode": "cors",
		"sec-fetch-site": "same-origin",
		"priority":       "u=1, i",
	}
	if cc != "" {
		base["cache-control"] = cc
	}

	return &BrowserSpecs{
		BrowserProfile:      profile,
		UserAgent:           ua,
		Identifier:          "edge_" + strconv.Itoa(version),
		OS:                  platform.secCHUAPlatform,
		BrowserName:         "edge",
		BrowserMajorVersion: version,
		InvariantHeaders:    invariant,
		CountryCode:         countryCode,
		BaseHeaders:         base,
		ForbiddenHeaders:    nil,
		MasterHeaderOrder:   headerOrderFor("edge"),
	}
}

func RandomBrowserSpecs(countryCode ...string) *BrowserSpecs {
	type entry struct {
		name   string
		weight float64
	}
	entries := []*entry{{"chrome", 0.76}, {"edge", 0.15}, {"firefox", 0.09}}
	for _, v := range entries {
		if !utils.ArrayContains(Config.Stealth.Browsers, v.name) {
			v.weight = 0
		}
	}

	if len(countryCode) <= 0 {
		k, _ := utils.RandomMapItem(&countryLanguages)
		countryCode = append(countryCode, k)
	}

	chosen := sampleWeighted(
		entries,
		func(e *entry) float64 { return e.weight },
	)
	switch chosen.name {
	case "firefox":
		return FirefoxSpecs(countryCode[0])
	case "edge":
		return EdgeSpecs(countryCode[0])
	default:
		return ChromeSpecs(countryCode[0])
	}
}

func (b *BrowserSpecs) PrettyPrint() {
	const (
		reset  = "\033[0m"
		cyan   = "\033[36m"
		yellow = "\033[33m"
		blue   = "\033[34m"
		green  = "\033[32m"
		gray   = "\033[90m"
	)
	hr := cyan + strings.Repeat("─", 100) + reset
	fmt.Println("\n" + hr)
	fmt.Printf("%sBROWSER%s  %s%s%s\n", yellow, reset, green, b.Identifier, reset)
	fmt.Printf("UA: %s%s%s\n", gray, b.UserAgent, reset)

	fmt.Printf("\n%sINVARIANT HEADERS%s\n", yellow, reset)
	for k, v := range b.InvariantHeaders {
		fmt.Printf("  %s%-35s%s %s\n", blue, k+":", reset, v)
	}
	fmt.Printf("\n%sBASE HEADERS%s\n", yellow, reset)
	for k, v := range b.BaseHeaders {
		fmt.Printf("  %s%-35s%s %s\n", blue, k+":", reset, v)
	}
	if len(b.ForbiddenHeaders) > 0 {
		fmt.Printf("\n%sFORBIDDEN HEADERS%s\n", yellow, reset)
		for _, h := range b.ForbiddenHeaders {
			fmt.Printf("  %s%s%s\n", blue, h, reset)
		}
	}
	fmt.Printf("\n%sHEADER ORDER%s\n%s%s%s\n", yellow, reset, gray, strings.Join(b.MasterHeaderOrder, " → "), reset)
	fmt.Println(hr + "\n")
}

func (b *BrowserSpecs) JSON() (string, error) {
	out, err := json.MarshalIndent(map[string]any{
		"identifier":        b.Identifier,
		"user_agent":        b.UserAgent,
		"invariant_headers": b.InvariantHeaders,
		"base_headers":      b.BaseHeaders,
		"forbidden_headers": b.ForbiddenHeaders,
		"header_order":      b.MasterHeaderOrder,
	}, "", "  ")
	return string(out), err
}
