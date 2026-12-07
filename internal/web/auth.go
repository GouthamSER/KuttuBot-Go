package web

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"net/url"
	"sort"
	"strings"
)

// parseQuery = parse_qsl(keep_blank_values=True) into a map (last value wins).
func parseQuery(s string) (map[string]string, error) {
	q, err := url.ParseQuery(s)
	if err != nil {
		return nil, err
	}
	out := make(map[string]string, len(q))
	for k, v := range q {
		out[k] = v[len(v)-1]
	}
	return out, nil
}

func hmacOK(vals map[string]string, botToken, got string) bool {
	keys := make([]string, 0, len(vals))
	for k := range vals {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	parts := make([]string, len(keys))
	for i, k := range keys {
		parts[i] = k + "=" + vals[k]
	}
	m := hmac.New(sha256.New, []byte("WebAppData"))
	m.Write([]byte(botToken))
	secret := m.Sum(nil)
	m2 := hmac.New(sha256.New, secret)
	m2.Write([]byte(strings.Join(parts, "\n")))
	return hmac.Equal([]byte(hex.EncodeToString(m2.Sum(nil))), []byte(got))
}
