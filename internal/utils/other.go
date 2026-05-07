package utils

import (
	"crypto/rand"
	"math"
	"math/big"
	mrand "math/rand"
	"net/url"
	"strings"
)

func RandomBandwidth() float64 {
	value := 55000000 + mrand.Float64()*5000000
	return math.Round(value*1e7) / 1e7
}

// EncodeMap encodes a map[string]string into application/x-www-form-urlencoded string
func EncodeMap(m map[string]string, keyOrder []string) string {
	var buf strings.Builder
	for i, k := range keyOrder {
		if _, ok := m[k]; !ok || m[k] == "" {
			continue
		}
		if i > 0 {
			buf.WriteByte('&')
		}
		buf.WriteString(url.QueryEscape(k))
		buf.WriteByte('=')
		buf.WriteString(url.QueryEscape(m[k]))
	}
	return buf.String()
}

// RandomIntRange returns a secure random int64 between [min, max]
func RandomIntRange(min, max int64) int64 {
	if min > max {
		min, max = max, min
	}
	if min == max {
		return min
	}
	diff := max - min + 1
	n, err := rand.Int(rand.Reader, big.NewInt(diff))
	if err != nil {
		return min
	}
	return n.Int64() + min
}

// RandomMapItem returns a random key-value pair from the given map
func RandomMapItem[T any, K comparable](m *map[K]T) (K, T) {
	var (
		emptyT T
		emptyK K
	)

	if m == nil || len(*m) == 0 {
		return emptyK, emptyT
	}

	// Convert map keys to slice
	keys := make([]K, 0, len(*m))
	for k := range *m {
		keys = append(keys, k)
	}

	// Select a random key
	idx, err := rand.Int(rand.Reader, big.NewInt(int64(len(keys))))
	if err != nil {
		return emptyK, emptyT
	}

	selectedKey := keys[idx.Int64()]
	return selectedKey, (*m)[selectedKey]
}

// RandomArrayItem returns a random item from a slice
func RandomArrayItem[T any](weights []float64, arr ...T) T {
	var zero T
	if len(arr) == 0 || len(arr) != len(weights) {
		return zero
	}

	const epsilon = 0.05
	noisy := make([]float64, len(weights))
	var total float64

	for i, w := range weights {
		if w <= 0 {
			continue
		}
		r, err := cryptoFloat64()
		if err != nil {
			return zero
		}
		noise := (r*2 - 1) * epsilon * w
		val := w + noise
		if val < 0 {
			val = 0
		}
		noisy[i] = val
		total += val
	}

	if total == 0 {
		return zero
	}

	r, err := cryptoFloat64()
	if err != nil {
		return zero
	}

	threshold := r * total
	var cumulative float64
	for i, w := range noisy {
		if w <= 0 {
			continue
		}
		cumulative += w
		if threshold < cumulative {
			return arr[i]
		}
	}

	return arr[len(arr)-1]
}

func cryptoFloat64() (float64, error) {
	n, err := rand.Int(rand.Reader, new(big.Int).SetInt64(1<<53))
	if err != nil {
		return 0, err
	}
	return float64(n.Int64()) / (1 << 53), nil
}

// RandomBoolWithProb returns true with probability `p` (0 ≤ p ≤ 1)
func RandomBoolWithProb(p float64) bool {
	if p <= 0 {
		return false
	}
	if p >= 1 {
		return true
	}
	const scale = 10000
	threshold := int64(p * scale)

	val, err := rand.Int(rand.Reader, big.NewInt(scale))
	if err != nil {
		return false
	}
	return val.Int64() < threshold
}

// ChooseCrypto picks a random string from a slice using secure randomness
func ChooseCrypto(choices []string) string {
	if len(choices) == 0 {
		return ""
	}
	idx, err := rand.Int(rand.Reader, big.NewInt(int64(len(choices))))
	if err != nil {
		return ""
	}
	return choices[idx.Int64()]
}
