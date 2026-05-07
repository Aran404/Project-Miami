package client

import (
	"bytes"
	"compress/flate"
	"compress/gzip"
	"compress/zlib"
	"errors"
	"fmt"
	"io"
	"net/url"
	"strings"
	"time"

	"github.com/Aran404/aura-streamer/internal/utils"
	"github.com/andybalholm/brotli"
	http "github.com/bogdanfinn/fhttp"
	tls_client "github.com/bogdanfinn/tls-client"
	"github.com/klauspost/compress/zstd"
)

var (
	NoCookieDomains = []string{"spclient", "apresolve", "events", "api-partner", "clienttoken"}

	cookieSetHosts = []string{
		"accounts.spotify.com",
		"open.spotify.com",
		"www.spotify.com",
		"gue1-spclient.spotify.com",
		"api.spotify.com",
		"partner.spotify.com",
	}

	spotifyHosts = []string{
		"https://spotify.com",
		"https://www.spotify.com",
		"https://accounts.spotify.com",
		"https://open.spotify.com",
		"https://challenge.spotify.com",
	}

	fetchContextKeys = []string{
		"sec-fetch-dest",
		"sec-fetch-mode",
		"sec-fetch-site",
		"sec-fetch-user",
	}
)

func ForceHttpsRedirect(req *http.Request, via []*http.Request) error {
	if req.URL.Scheme == "http" {
		req.URL.Scheme = "https"
	}

	return nil
}

func buildClientOptions(specs *BrowserSpecs, proxy string) ([]tls_client.HttpClientOption, []tls_client.HttpClientOption) {
	base := []tls_client.HttpClientOption{
		tls_client.WithTimeoutSeconds(Config.Settings.ClientTimeout),
		tls_client.WithClientProfile(*specs.BrowserProfile),
		tls_client.WithBandwidthTracker(),
		tls_client.WithCustomRedirectFunc(ForceHttpsRedirect),
	}

	if specs.BrowserName == "chrome" || specs.BrowserName == "edge" {
		base = append(base, tls_client.WithRandomTLSExtensionOrder())
	}

	if proxy != "" {
		if !strings.HasPrefix(proxy, "http://") && !strings.HasPrefix(proxy, "https://") {
			proxy = "http://" + proxy
		}
		if strings.Count(proxy, ":") != 2 && !strings.Contains(proxy, "@") {
			panic("invalid proxy format: expected http://user:pass@host:port")
		}
		base = append(base, tls_client.WithProxyUrl(proxy))
	}

	jar := tls_client.NewCookieJar(tls_client.WithAllowEmptyCookies())
	return base, append(base, tls_client.WithCookieJar(jar))
}

func newTLSClient(opts []tls_client.HttpClientOption) tls_client.HttpClient {
	c, err := tls_client.NewHttpClient(tls_client.NewNoopLogger(), opts...)
	if err != nil {
		utils.LogError(utils.GetStackTrace(), "could not create http client: %v", err)
	}
	return c
}

func NewClient(specs *BrowserSpecs, proxy ...string) *HttpClient {
	p := ""
	if len(proxy) > 0 {
		p = proxy[0]
	}
	base, withJar := buildClientOptions(specs, p)
	return &HttpClient{
		Client:          newTLSClient(withJar),
		StateLessClient: newTLSClient(base),
		Browser:         specs,
	}
}

func (c *HttpClient) Close() { c.Client.CloseIdleConnections() }

func assembleHeaders(req *http.Request, specs *BrowserSpecs, props *RequestProperties, isFirst bool) {
	if props != nil && props.ProperHeader != nil {
		req.Header = props.ProperHeader.Clone()
		return
	}

	req.Header = make(http.Header)

	lk := strings.ToLower

	invariantKeys := make(map[string]struct{}, len(specs.InvariantHeaders))
	for k := range specs.InvariantHeaders {
		invariantKeys[lk(k)] = struct{}{}
	}
	forbiddenSet := make(map[string]struct{}, len(specs.ForbiddenHeaders))
	for _, k := range specs.ForbiddenHeaders {
		forbiddenSet[lk(k)] = struct{}{}
	}

	set := func(k, v string) { req.Header[lk(k)] = []string{v} }

	for k, v := range specs.BaseHeaders {
		set(k, v)
	}

	if isFirst {
		callerHasFetchCtx := false
		if props != nil {
			for _, fk := range fetchContextKeys {
				if _, ok := props.Headers[fk]; ok {
					callerHasFetchCtx = true
					break
				}
			}
		}
		if !callerHasFetchCtx {
			for k, v := range navigateDefaults {
				set(k, v)
			}
		}
	} else {
		delete(req.Header, "sec-fetch-user")
		delete(req.Header, "upgrade-insecure-requests")
	}

	if props != nil {
		for k, v := range props.Headers {
			k = lk(k)
			if _, protected := invariantKeys[k]; protected {
				continue // silently ignore attempts to override invariant headers
			}
			if _, forbidden := forbiddenSet[k]; forbidden {
				continue
			}
			set(k, v)
		}
	}

	for k, v := range specs.InvariantHeaders {
		set(k, v)
	}

	for _, k := range specs.ForbiddenHeaders {
		delete(req.Header, lk(k))
	}
	for _, k := range specs.ExcludeHeaders {
		delete(req.Header, lk(k))
	}

	if len(specs.MasterHeaderOrder) > 0 {
		order := make([]string, 0, len(specs.MasterHeaderOrder))
		for _, k := range specs.MasterHeaderOrder {
			k = lk(k)
			if _, exists := req.Header[k]; exists {
				order = append(order, k)
			}
		}
		req.Header[http.HeaderOrderKey] = order
	}
}

func buildRequest(method, urlStr string, props *RequestProperties) (*http.Request, error) {
	if props != nil && len(props.Queries) > 0 {
		q := make([]string, 0, len(props.Queries))
		for k, v := range props.Queries {
			q = append(q, k+"="+url.QueryEscape(v))
		}
		urlStr = strings.TrimSuffix(urlStr, "/") + "/" + "?" + strings.Join(q, "&")
	}

	var body io.Reader
	if props != nil && len(props.Body) > 0 {
		body = bytes.NewReader(props.Body)
	}

	return http.NewRequest(method, urlStr, body)
}

func decodeResponseBody(resp *http.Response) ([]byte, error) {
	raw, err := io.ReadAll(resp.Body)
	if err != nil && !(errors.Is(err, io.EOF) && len(raw) > 0) {
		return nil, nil
	}

	if len(raw) == 0 {
		return raw, nil
	}

	encoding := strings.ToLower(strings.TrimSpace(resp.Header.Get("Content-Encoding")))

	switch encoding {
	case "", "identity":
		return raw, nil

	case "gzip":
		r, err := gzip.NewReader(bytes.NewReader(raw))
		if err != nil {
			return raw, nil // Fallback on init failure
		}
		defer r.Close()
		decompressed, err := io.ReadAll(r)
		if err != nil {
			return raw, nil // Fallback on read failure (lazy header checks)
		}
		return decompressed, nil

	case "br":
		r := brotli.NewReader(bytes.NewReader(raw))
		decompressed, err := io.ReadAll(r)
		if err != nil {
			return raw, nil
		}
		return decompressed, nil

	case "zstd":
		r, err := zstd.NewReader(bytes.NewReader(raw))
		if err != nil {
			return raw, nil
		}
		defer r.Close()
		decompressed, err := io.ReadAll(r)
		if err != nil {
			return raw, nil
		}
		return decompressed, nil

	case "deflate":
		r, err := zlib.NewReader(bytes.NewReader(raw))
		if err == nil {
			defer r.Close()
			decompressed, err := io.ReadAll(r)
			if err == nil {
				return decompressed, nil
			}
		}

		fr := flate.NewReader(bytes.NewReader(raw))
		defer fr.Close()
		decompressed, err := io.ReadAll(fr)
		if err != nil {
			return raw, nil // Ultimate fallback
		}
		return decompressed, nil

	default:
		return raw, nil
	}
}

func (c *HttpClient) handleResp(resp *http.Response) (*ResponseProperties, error) {
	if resp == nil || resp.Body == nil {
		return nil, errors.New("nil response")
	}
	defer resp.Body.Close()

	body, err := decodeResponseBody(resp)
	if err != nil {
		return nil, err
	}

	respHeaders := make(map[string][]string, len(resp.Header))
	for k, vals := range resp.Header {
		if len(vals) > 0 {
			respHeaders[strings.ToLower(k)] = append([]string(nil), vals...)
		}
	}

	return &ResponseProperties{
		Response:     ResponseHelper(body),
		Status:       StatusHelper(resp.StatusCode),
		Headers:      respHeaders,
		HttpResponse: resp,
	}, nil
}

func (c *HttpClient) Request(method, urlStr string, props *RequestProperties) (*ResponseProperties, error) {
	client := c.Client
	for _, domain := range NoCookieDomains {
		if strings.Contains(urlStr, domain) {
			client = c.StateLessClient
			break
		}
	}

	isFirst := c.requestsSent == 0

	var (
		resp *http.Response
		err  error
	)

	for attempt := range 3 {
		req, reqErr := buildRequest(method, urlStr, props)
		if reqErr != nil {
			return nil, reqErr
		}

		assembleHeaders(req, c.Browser, props, isFirst)

		resp, err = client.Do(req)
		if err != nil {
			isNetwork := errors.Is(err, io.EOF) ||
				strings.Contains(err.Error(), "EOF") ||
				strings.Contains(strings.ToLower(err.Error()), "proxy") ||
				strings.Contains(strings.ToLower(err.Error()), "http:")
			if attempt < 2 && isNetwork {
				time.Sleep(time.Duration(attempt+1) * 200 * time.Millisecond)
				continue
			}
			return nil, err
		}

		c.requestsSent++
		break
	}

	if method != "GET" && method != "HEAD" {
		defer c.addJitter()
	}
	return c.handleResp(resp)
}

func (c *HttpClient) AllCookiesForSpotify() (map[string]string, error) {
	if c.Client == nil {
		return nil, fmt.Errorf("http client is nil")
	}
	jar := c.Client.GetCookieJar()
	if jar == nil {
		return nil, fmt.Errorf("cookie jar is nil")
	}

	results := make(map[string]string)
	for _, raw := range spotifyHosts {
		u, _ := url.Parse(raw)
		for _, ck := range jar.Cookies(&url.URL{Scheme: u.Scheme, Host: "spotify.com"}) {
			results[ck.Name] = ck.Value
		}
		for _, ck := range jar.Cookies(u) {
			results[ck.Name] = ck.Value
		}
	}

	if len(results) == 0 {
		return nil, fmt.Errorf("no spotify cookies in jar")
	}
	return results, nil
}

func (c *HttpClient) GetCookie(name string) string {
	cookies, _ := c.AllCookiesForSpotify()
	return cookies[name]
}

func buildSpotifyCookie(name, value string) *http.Cookie {
	httpOnly := utils.ArrayContains([]string{"sp_dc", "sp_m", "sp_landing"}, name)
	hostPrefixed := strings.HasPrefix(name, "__Host-")
	ck := &http.Cookie{
		Name:     name,
		Value:    value,
		Path:     "/",
		HttpOnly: httpOnly,
		Secure:   strings.HasPrefix(name, "sp_") || hostPrefixed,
	}
	if !hostPrefixed {
		ck.Domain = ".spotify.com"
	}
	return ck
}

func (c *HttpClient) SetCookie(name, value string) {
	jar := c.Client.GetCookieJar()
	if jar == nil {
		return
	}
	ck := buildSpotifyCookie(name, value)
	for _, host := range cookieSetHosts {
		jar.SetCookies(&url.URL{Scheme: "https", Host: host}, []*http.Cookie{ck})
	}
}
