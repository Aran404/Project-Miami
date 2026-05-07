package client

import (
	"encoding/json"
	"errors"
	"io"
	"reflect"

	"github.com/Aran404/aura-streamer/internal/utils"
	http "github.com/bogdanfinn/fhttp"
	tls_client "github.com/bogdanfinn/tls-client"
	"github.com/bogdanfinn/tls-client/profiles"
)

var Config = utils.GetConfig()

type BrowserSpecs struct {
	BrowserProfile      *profiles.ClientProfile
	UserAgent           string
	Identifier          string
	OS                  string
	BrowserName         string
	BrowserMajorVersion int
	CountryCode         string

	InvariantHeaders  map[string]string
	BaseHeaders       map[string]string
	ForbiddenHeaders  []string
	ExcludeHeaders    []string
	MasterHeaderOrder []string
}

type RequestProperties struct {
	Headers      map[string]string
	Body         []byte
	Queries      map[string]string
	ProperHeader http.Header
}

var navigateDefaults = map[string]string{
	"sec-fetch-dest":            "document",
	"sec-fetch-mode":            "navigate",
	"sec-fetch-site":            "none",
	"sec-fetch-user":            "?1",
	"upgrade-insecure-requests": "1",
}

type CountingReader struct {
	R io.Reader
	N int64
}

func (c *CountingReader) Read(p []byte) (int, error) {
	n, err := c.R.Read(p)
	c.N += int64(n)
	return n, err
}

type HttpClient struct {
	requestsSent      int
	jitterBaselineMs  int
	jitterOutlierProb float64
	jitterVariancePct int
	jitterReqCount    int
	jitterNextDrift   int

	Client          tls_client.HttpClient
	StateLessClient tls_client.HttpClient
	Browser         *BrowserSpecs
}

type ExtraParams struct {
	Version  int
	Platform string
}

type ResponseProperties struct {
	Response     ResponseHelper
	Status       StatusHelper
	Headers      map[string][]string
	HttpResponse *http.Response
}

type StatusHelper int

func (s StatusHelper) Success() bool { return s >= 200 && s < 300 }
func (s StatusHelper) Fail() bool    { return !s.Success() }

type ResponseHelper []byte

func (r ResponseHelper) String() string { return string(r) }
func (r ResponseHelper) Bytes() []byte  { return r }

func (r ResponseHelper) Map() (utils.Mapany, error) {
	var m utils.Mapany
	return m, json.Unmarshal(r, &m)
}

func (r ResponseHelper) Json(T any) error {
	if reflect.ValueOf(T).IsNil() || reflect.ValueOf(T).Kind() != reflect.Ptr {
		return errors.New("T must be a pointer to a struct")
	}
	return json.Unmarshal(r, T)
}
