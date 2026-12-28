package shared

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"regexp"
	"strings"
)

type Data = map[string]any

func Str(a Data, k string) string   { v, _ := a[k].(string); return v }
func Number(a Data, k string) int64 { v, _ := a[k].(float64); return int64(v) }

var Sensitive = regexp.MustCompile(`(?i)\b(sw_|inv_|dev_|web_|ws_)[a-z0-9_-]{40,}|-----BEGIN [A-Z ]*PRIVATE KEY-----|\b(bearer\s+|sk-)[a-z0-9._-]{12,}|(password|api[_-]?key|secret|token)\s*["']?\s*[:=]\s*["']?[^\s]{4,}`)

func ValidName(s string) bool {
	return strings.TrimSpace(s) != "" && len(s) <= 128 && !Sensitive.MatchString(s) && !strings.ContainsAny(s, "\x00\r\n")
}

func Secret(prefix string) string {
	b := make([]byte, 32)
	rand.Read(b)
	return prefix + "_" + base64.RawURLEncoding.EncodeToString(b)
}

func ValidBindingToken(s string) bool {
	if len(s) != 46 || !strings.HasPrefix(s, "sw_") {
		return false
	}
	b, err := base64.RawURLEncoding.Strict().DecodeString(s[3:])
	return err == nil && len(b) == 32
}

func Digest(value string) []byte {
	sum := sha256.Sum256([]byte(value))
	return sum[:]
}
