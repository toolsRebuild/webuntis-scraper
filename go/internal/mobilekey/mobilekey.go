// Package mobilekey is mobile_key.py: the Untis Mobile key, which logs in
// without the password. WebUntis shows it in the profile under "Data
// access"; the app derives one-time codes (TOTP) from it.
package mobilekey

import (
	"crypto/hmac"
	"crypto/sha1"
	"encoding/base32"
	"encoding/binary"
	"fmt"
	"net/url"
	"strings"
	"time"

	"github.com/toolsRebuild/webuntis-scraper/go/internal/config"
	"github.com/toolsRebuild/webuntis-scraper/go/internal/pytext"
)

func decode(key string) ([]byte, error) {
	key = strings.ReplaceAll(strings.Join(pytext.Split(key), ""), "-", "")
	key = strings.TrimRight(strings.ToUpper(key), "=")
	secret, err := base32.StdEncoding.WithPadding(base32.NoPadding).DecodeString(key)
	// Lengths that no padding can complete; Python's b32decode refuses them.
	rest := len(key) % 8
	if err != nil || len(secret) == 0 || rest == 1 || rest == 3 || rest == 6 {
		// Never include the key itself: this ends up in logs and terminals.
		return nil, &config.ValueError{Msg: "not a valid Untis Mobile key (expected letters A-Z and digits 2-7)"}
	}
	return secret, nil
}

// OneTimeCode is the RFC 6238 code at t (SHA-1, 30 seconds, 6 digits).
func OneTimeCode(key string, t time.Time) (string, error) {
	secret, err := decode(key)
	if err != nil {
		return "", err
	}
	mac := hmac.New(sha1.New, secret)
	_ = binary.Write(mac, binary.BigEndian, uint64(t.Unix()/30))
	digest := mac.Sum(nil)
	offset := digest[len(digest)-1] & 0x0F
	number := binary.BigEndian.Uint32(digest[offset:offset+4]) & 0x7FFFFFFF
	return fmt.Sprintf("%06d", number%1_000_000), nil
}

// firstNonBlank is parse_qs(…).get(name)[0]: Python drops blank values.
func firstNonBlank(values []string) string {
	for _, v := range values {
		if v != "" {
			return v
		}
	}
	return ""
}

// Parse returns the key and the username from the key itself or from the
// QR code's untis:// link; the username is "" for a plain key.
func Parse(text string) (key, username string, err error) {
	key = pytext.Strip(text)
	if strings.HasPrefix(strings.ToLower(key), "untis://") {
		link, _, _ := strings.Cut(key, "#")
		_, query, _ := strings.Cut(link, "?")
		// A malformed pair is skipped, the others are still returned.
		values, _ := url.ParseQuery(query)
		key, username = firstNonBlank(values["key"]), firstNonBlank(values["user"])
	}
	if _, err := decode(key); err != nil {
		return "", "", err
	}
	return key, username, nil
}
