package main

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"regexp"
	"strings"
)

type data = map[string]any

func str(a data, k string) string   { v, _ := a[k].(string); return v }
func number(a data, k string) int64 { v, _ := a[k].(float64); return int64(v) }

var sensitive = regexp.MustCompile(`(?i)\b(sw_|inv_|dev_)[a-z0-9_-]{40,}|-----BEGIN [A-Z ]*PRIVATE KEY-----|\b(bearer\s+|sk-)[a-z0-9._-]{12,}|(password|api[_-]?key|secret|token)\s*["']?\s*[:=]\s*["']?[^\s]{4,}`)

func validName(s string) bool {
	return strings.TrimSpace(s) != "" && len(s) <= 128 && !sensitive.MatchString(s) && !strings.ContainsAny(s, "\x00\r\n")
}

func secret(prefix string) string {
	b := make([]byte, 32)
	rand.Read(b)
	return prefix + "_" + base64.RawURLEncoding.EncodeToString(b)
}

func validBindingToken(s string) bool {
	if len(s) != 46 || !strings.HasPrefix(s, "sw_") {
		return false
	}
	b, err := base64.RawURLEncoding.Strict().DecodeString(s[3:])
	return err == nil && len(b) == 32
}

func digest(value string) []byte {
	sum := sha256.Sum256([]byte(value))
	return sum[:]
}
