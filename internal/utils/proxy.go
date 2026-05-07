package utils

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

type Proxy struct {
	Host     string
	Port     string
	Username string
	Password string
	Scheme   string
}

func (p Proxy) String() string {
	scheme := p.Scheme
	if scheme == "" {
		scheme = "http"
	}
	if p.Username != "" {
		return fmt.Sprintf("%s://%s:%s@%s:%s", scheme, p.Username, p.Password, p.Host, p.Port)
	}
	return fmt.Sprintf("%s://%s:%s", scheme, p.Host, p.Port)
}

func ParseProxy(raw string) (Proxy, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return Proxy{}, fmt.Errorf("empty proxy string")
	}

	if idx := strings.Index(raw, "://"); idx != -1 {
		return parseURL(raw)
	}

	if strings.Contains(raw, "@") {
		return parseAtForm(raw)
	}

	return parseColonForm(raw)
}

func parseURL(raw string) (Proxy, error) {
	normalised := strings.Replace(raw, "socks4a://", "socks4://", 1)

	u, err := url.Parse(normalised)
	if err != nil {
		return Proxy{}, fmt.Errorf("invalid proxy URL %q: %w", raw, err)
	}

	host := u.Hostname()
	port := u.Port()
	if host == "" || port == "" {
		return Proxy{}, fmt.Errorf("could not extract host/port from %q", raw)
	}

	scheme := strings.ToLower(u.Scheme)
	if scheme == "" {
		scheme = "http"
	}

	p := Proxy{Host: host, Port: port, Scheme: scheme}
	if u.User != nil {
		p.Username = u.User.Username()
		p.Password, _ = u.User.Password()
	}
	return p, nil
}

func parseAtForm(raw string) (Proxy, error) {
	atIdx := strings.Index(raw, "@")
	left := raw[:atIdx]
	right := raw[atIdx+1:]

	leftParts := strings.SplitN(left, ":", 2)
	rightParts := strings.SplitN(right, ":", 2)

	if isPort(rightParts[len(rightParts)-1]) {
		return buildProxy(rightParts, leftParts, "http")
	}
	return buildProxy(leftParts, rightParts, "http")
}

func parseColonForm(raw string) (Proxy, error) {
	parts := strings.SplitN(raw, ":", 4)

	switch len(parts) {
	case 2:
		if !isPort(parts[1]) {
			return Proxy{}, fmt.Errorf("invalid port in %q", raw)
		}
		return Proxy{Host: parts[0], Port: parts[1], Scheme: "http"}, nil

	case 4:
		if isPort(parts[1]) {
			return Proxy{Host: parts[0], Port: parts[1], Username: parts[2], Password: parts[3], Scheme: "http"}, nil
		}
		if isPort(parts[3]) {
			return Proxy{Host: parts[2], Port: parts[3], Username: parts[0], Password: parts[1], Scheme: "http"}, nil
		}
		return Proxy{}, fmt.Errorf("cannot determine host/port ordering in %q", raw)

	default:
		return Proxy{}, fmt.Errorf("unrecognised proxy format %q", raw)
	}
}

func buildProxy(hostPort, userPass []string, scheme string) (Proxy, error) {
	if len(hostPort) < 2 || !isPort(hostPort[1]) {
		return Proxy{}, fmt.Errorf("invalid host:port segment %v", hostPort)
	}
	p := Proxy{Host: hostPort[0], Port: hostPort[1], Scheme: scheme}
	if len(userPass) == 2 {
		p.Username = userPass[0]
		p.Password = userPass[1]
	}
	return p, nil
}

func isPort(s string) bool {
	if s == "" || len(s) > 5 {
		return false
	}
	n := 0
	for _, c := range s {
		if c < '0' || c > '9' {
			return false
		}
		n = n*10 + int(c-'0')
	}
	return n >= 1 && n <= 65535
}

var (
	proxyClientCache sync.Map
	geoOnce          sync.Once
)

type geoResponse struct {
	CountryCode string `json:"countryCode"`
}

func getProxyClient(proxy string) (*http.Client, error) {
	if v, ok := proxyClientCache.Load(proxy); ok {
		return v.(*http.Client), nil
	}

	proxyURL, err := url.Parse(proxy)
	if err != nil {
		return nil, fmt.Errorf("invalid proxy URL: %w", err)
	}

	transport := &http.Transport{
		Proxy:                 http.ProxyURL(proxyURL),
		TLSHandshakeTimeout:   5 * time.Second,
		ResponseHeaderTimeout: 5 * time.Second,
		MaxIdleConns:          4,
		MaxIdleConnsPerHost:   4,
		IdleConnTimeout:       30 * time.Second,
		DisableKeepAlives:     false,
	}

	client := &http.Client{
		Transport: transport,
		Timeout:   10 * time.Second,
	}

	actual, loaded := proxyClientCache.LoadOrStore(proxy, client)
	if loaded {
		transport.CloseIdleConnections()
		return actual.(*http.Client), nil
	}

	return client, nil
}

func GetProxyCountry(proxy string) (string, error) {
	client, err := getProxyClient(proxy)
	if err != nil {
		return "", err
	}

	req, err := http.NewRequest(http.MethodGet, "https://ipapi.co/json/", nil)
	if err != nil {
		return "", fmt.Errorf("creating request: %w", err)
	}
	req.Header.Set("User-Agent", "Mozilla/5.0")
	req.Header.Set("Accept", "application/json")

	resp, err := client.Do(req)
	if err != nil {
		return "", fmt.Errorf("geo request failed: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("geo API returned %d", resp.StatusCode)
	}

	body, err := io.ReadAll(io.LimitReader(resp.Body, 2048))
	if err != nil {
		return "", fmt.Errorf("reading geo response: %w", err)
	}

	var geo geoResponse
	if err := json.Unmarshal(body, &geo); err != nil {
		return "", fmt.Errorf("parsing geo response: %w", err)
	}

	if len(geo.CountryCode) != 2 {
		return "", fmt.Errorf("unexpected country code: %q", geo.CountryCode)
	}

	return strings.ToUpper(geo.CountryCode), nil
}

func PurgeProxyClient(proxy string) {
	if v, ok := proxyClientCache.LoadAndDelete(proxy); ok {
		v.(*http.Client).Transport.(*http.Transport).CloseIdleConnections()
	}
}
