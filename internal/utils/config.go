package utils

import (
	"encoding/json"
	"os"
	"time"
)

var (
	CONFIG_PATH string
	Config      = &ConfigType{}
)

type ConfigType struct {
	Stealth struct {
		EnableJitters  bool     `json:"enable_jitters"`
		JitterRangeMs  []int    `json:"jitter_range_ms,omitempty"`
		AvgMsPerAction int      `json:"avg_ms_per_action"`
		Browsers       []string `json:"browsers"`
		Os             []string `json:"os"`
	} `json:"stealth"`
	Settings struct {
		Country       string `json:"country"`
		UseProxy      bool   `json:"use_proxy"`
		ClientTimeout int    `json:"client_timeout"`
		MaxThreads    int    `json:"max_threads"`
		Iterations    int    `json:"iterations"`
		TrackCosts    bool   `json:"track_costs"`
		VerboseCosts  bool   `json:"verbose_costs"`
	} `json:"settings"`
	Stream struct {
		DeleteAllDevicesBeforeStream bool `json:"delete_all_devices_before_stream"`
		DeleteDeviceAfterStream      bool `json:"delete_device_after_stream"`
		ShuffleCookies               bool `json:"shuffle_cookies"`
		ShuffleTracks                bool `json:"shuffle_tracks"`
		ReuseCookieAfterUse          bool `json:"reuse_cookie_after_use"`
		VerifyCookiesBeforeStart     bool `json:"verify_cookies_before_start"`
	} `json:"stream"`
	Captcha struct {
		APIKey            string  `json:"api_key"`
		Provider          string  `json:"provider"`
		UseProxy          bool    `json:"use_proxy"`
		CostPerV3ECaptcha float64 `json:"cost_per_v3e_captcha"`
		CostPerV2ECaptcha float64 `json:"cost_per_v2e_captcha"`
	} `json:"captcha"`
	Proxy struct {
		RouteLocalHostPort         string   `json:"route_local_host_port"`
		ShuffleProxies             bool     `json:"shuffle_proxies"`
		DeleteProxyAfterUse        bool     `json:"delete_proxy_after_use"`
		RunProxyCheckerBeforeStart bool     `json:"run_proxy_checker_before_start"`
		ProxyCostPerGb             float64  `json:"proxy_cost_per_gb"`
		File                       string   `json:"file"`
		Workers                    int      `json:"workers"`
		TimeoutMs                  int      `json:"timeout_ms"`
		MaxLatencyMs               int      `json:"max_latency_ms"`
		TopN                       float64  `json:"top_n"`
		GoodPrefixes               []string `json:"good_prefixes"`
		ExportAllAlive             bool     `json:"export_all_alive"`
	} `json:"proxy"`
}

func exists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

func init() {
	CONFIG_PATH = FindAbsolutePath("config.json")
	LoadJson(CONFIG_PATH, Config)
	go WaitForChanges(Config, CONFIG_PATH)
}

func AssureConfig() *ConfigType {
	if Config == nil {
		LoadJson(CONFIG_PATH, Config)
	}
	return Config
}

func GetConfig() *ConfigType {
	return Config
}

func WaitForChanges(c *ConfigType, path string) {
	for {
		LoadJsonUnsafe(path, c)
		time.Sleep(time.Millisecond * 100)
	}
}

func LoadJson(file string, c any) {
	jsonFile, err := os.Open(file)
	if err != nil {
		LogPanic(GetStackTrace(), "%v", err)
	}

	defer jsonFile.Close()
	if err := json.NewDecoder(jsonFile).Decode(c); err != nil {
		LogPanic(GetStackTrace(), "%v", err)
	}
}

func LoadJsonUnsafe(file string, c any) {
	jsonFile, _ := os.Open(file)
	defer jsonFile.Close()
	json.NewDecoder(jsonFile).Decode(c)
}
