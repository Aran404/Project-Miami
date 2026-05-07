package utils

import (
	"crypto/rand"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"math"
	"math/big"
	mathrand "math/rand"
	"regexp"
	"strings"
	"time"

	"github.com/jaswdr/faker/v2"
)

const (
	CHAR_LIST   = "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ"
	NUMBER_LIST = "0123456789"
	SYMBOL_LIST = "!@"
)

var (
	f         = faker.New()
	EmailList = []string{"@gmail.com", "@yahoo.com", "@outlook.com", "@hotmail.com"}
)

func CryptoRandIntn(n int) int {
	if n <= 0 {
		return 0
	}
	max := big.NewInt(int64(n))
	result, err := rand.Int(rand.Reader, max)
	if err != nil {
		panic(fmt.Sprintf("failed to generate crypto random int: %v", err))
	}
	return int(result.Int64())
}

func RandomString(n int, charset ...string) string {
	chars := CHAR_LIST
	if len(charset) > 0 {
		chars = charset[0]
	}

	b := make([]byte, n)
	for i := range b {
		b[i] = chars[CryptoRandIntn(len(chars))]
	}
	return string(b)
}

func RandomPassword() string {
	return RandomString(12) + RandomString(4, NUMBER_LIST) + RandomString(4, SYMBOL_LIST)
}

func choose(weights []int) int {
	total := 0
	for _, w := range weights {
		total += w
	}
	r := CryptoRandIntn(total)
	curr := 0
	for i, w := range weights {
		curr += w
		if r < curr {
			return i
		}
	}
	return 0
}

func RandomRealisticUsername() string {
	first := strings.ToLower(f.Person().FirstName())
	last := strings.ToLower(f.Person().LastName())
	adjective := strings.ToLower(f.Lorem().Word())
	nick := strings.ToLower(f.Person().FirstName())[:CryptoRandIntn(3)+1]
	noun := strings.ToLower(f.Lorem().Word())

	sanitize := func(s string) string {
		return strings.Map(func(r rune) rune {
			if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
				return r
			}
			return -1
		}, s)
	}
	first, last, adjective, noun, nick = sanitize(first), sanitize(last), sanitize(adjective), sanitize(noun), sanitize(nick)

	if RandomBoolWithProb(0.08) {
		removeVowels := func(s string) string {
			return strings.Map(func(r rune) rune {
				switch r {
				case 'a', 'e', 'i', 'o', 'u':
					return -1
				}
				return r
			}, s)
		}
		first = removeVowels(first)
		if first == "" {
			first = strings.ToLower(f.Person().FirstName())
		}
	}

	digits := func() string {
		return RandomString(CryptoRandIntn(4)+2, NUMBER_LIST)
	}

	switch choose([]int{
		40,
		20,
		18,
		10,
		7,
		5,
	}) {
	case 0:
		return first + digits()
	case 1:
		return first + "." + last
	case 2:
		return first + "_" + last
	case 3:
		return nick + digits()
	case 4:
		return adjective + noun + digits()
	case 5:
		symbols := []string{".", "_", "-"}
		s := symbols[CryptoRandIntn(len(symbols))]
		return first + s + digits()
	}

	return first + digits()
}

func RandomEmail() string {
	return strings.ToLower(RandomString(12)) +
		RandomString(4, NUMBER_LIST) +
		EmailList[CryptoRandIntn(len(EmailList))]
}

func RandomRealisticEmail() string {
	if RandomBoolWithProb(0.03) {
		return RandomEmail()
	}

	first := strings.ToLower(f.Person().FirstName())
	last := strings.ToLower(f.Person().LastName())

	domains := []string{"gmail.com", "outlook.com", "hotmail.com", "yahoo.com", "icloud.com"}
	domainWeights := []int{65, 18, 8, 6, 3}
	domain := domains[choose(domainWeights)]

	sanitize := func(s string) string {
		return strings.Map(func(r rune) rune {
			if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '.' || r == '_' || r == '-' {
				return r
			}
			return -1
		}, s)
	}
	first = sanitize(first)
	last = sanitize(last)

	if len(first) < 4 {
		first += RandomString(1+CryptoRandIntn(2), NUMBER_LIST)
	}

	nick := first
	if len(nick) > 5 && RandomBoolWithProb(0.25) {
		nick = nick[:CryptoRandIntn(3)+3]
	}

	shortDigits := func() string { return RandomString(CryptoRandIntn(6)+2, NUMBER_LIST) }
	medDigits := func() string { return RandomString(CryptoRandIntn(5)+2, NUMBER_LIST) }

	separator := func() string {
		switch choose([]int{50, 30, 20}) {
		case 0:
			return "."
		case 1:
			return "_"
		}
		return ""
	}

	var local string

	switch choose([]int{
		55,
		25,
		12,
		8,
	}) {
	case 0:
		local = first + separator() + last + shortDigits()
	case 1:
		local = first + medDigits()
	case 2:
		local = nick + shortDigits()
	case 3:
		local = first + separator() + last + shortDigits()
	}

	if len(local) < 7 ||
		!strings.ContainsAny(local, "0123456789") &&
			!(strings.Contains(local, ".") || strings.Contains(local, "_") || strings.Contains(local, "-")) {
		local += medDigits()
	}

	return local + "@" + domain
}

func SerializeJSON(m Mapany) string {
	b, err := json.Marshal(m)
	if err != nil {
		panic(err)
	}
	return string(b)
}

func RandomDOB() string {
	year := CryptoRandIntn(50) + 1950
	month := CryptoRandIntn(12) + 1
	day := CryptoRandIntn(28) + 1

	return fmt.Sprintf("%04d-%02d-%02d", year, month, day)
}

func ExtractJsonFromHtml(response, key string) string {
	if !strings.Contains(response, key) {
		return ""
	}

	identifier := fmt.Sprintf(`"%s":"`, key)
	return strings.Split(strings.Split(response, identifier)[1], `"`)[0]
}

func ExtractIntJsonFromHtml(response, key string) string {
	if !strings.Contains(response, key) {
		return ""
	}

	identifier := fmt.Sprintf(`"%s":`, key)
	return strings.Split(strings.Split(response, identifier)[1], ",")[0]
}

func randomNibble() byte {
	b := make([]byte, 1)
	_, err := rand.Read(b)
	if err != nil {
		panic(err)
	}
	return b[0] & 0x0f
}

func SampleRand() float64 {
	var b [8]byte
	rand.Read(b[:])
	return float64(binary.LittleEndian.Uint64(b[:])) / float64(math.MaxUint64)
}

func GenerateTraceID() string {
	template := "10000000100040008000100000000000"
	result := make([]byte, len(template))

	for i := 0; i < len(template); i++ {
		c := template[i]

		if c == '0' || c == '1' || c == '8' {
			r := randomNibble()
			val := (int(c-'0') ^ int(r)) >> (int(c-'0') / 4)
			result[i] = "0123456789abcdef"[val&0x0f]
		} else {
			result[i] = c
		}
	}

	return string(result)
}

var (
	SentryPublicKey string
	SentryOrgID     string
	SampleRate      = "0.008"
)

func GenerateSentryContext(buildVersion string) (string, string) {
	if SentryPublicKey == "" {
		return "", ""
	}

	traceID := GenerateTraceID()
	spanID := traceID[0:16]
	sentryTrace := fmt.Sprintf("%s-%s-0", traceID, spanID)
	parts := []string{
		"sentry-environment=production",
		"sentry-release=" + buildVersion,
		"sentry-public_key=" + SentryPublicKey,
		"sentry-trace_id=" + traceID,
		"sentry-org_id=" + SentryOrgID,
		"sentry-sampled=false",
		"sentry-sample_rand=" + fmt.Sprint(SampleRand()),
		"sentry-sample_rate=" + SampleRate,
	}

	baggage := strings.Join(parts, ",")
	return sentryTrace, baggage
}

func HighResTimeSeconds() float64 {
	return float64(time.Now().UnixNano()) / 1e9
}

func ExtractHTTPSJSLinks(htmlContent string) []string {
	re := regexp.MustCompile(`(?i)https?://[^\s"'<>]+?\.js\b`)
	return re.FindAllString(htmlContent, -1)
}

func RandomHexString(length int) string {
	numBytes := (length + 1) / 2
	b := make([]byte, numBytes)

	_, err := rand.Read(b)
	if err != nil {
		rnd := mathrand.New(mathrand.NewSource(time.Now().UnixNano()))
		for i := range b {
			b[i] = byte(rnd.Intn(256))
		}
	}

	hexStr := hex.EncodeToString(b)
	return hexStr[:length]
}

type Mapany = map[string]any
