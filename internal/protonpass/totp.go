package protonpass

import (
	"crypto/hmac"
	"crypto/sha1"
	"crypto/sha256"
	"crypto/sha512"
	"encoding/base32"
	"encoding/binary"
	"errors"
	"fmt"
	"hash"
	"net/url"
	"strconv"
	"strings"
	"time"
)

var errKey = errors.New("This isn't a valid 2FA key.")

// Code computes a time-based one-time code (RFC 6238) and how many seconds it
// is still valid (PC-4). key is an otpauth://totp/ address or the bare Base32
// key; without other information SHA-1, 6 digits and 30 seconds, as Proton
// Pass does.
func Code(key string, now time.Time) (code string, remaining int, err error) {
	secret, algorithm, digits, period := strings.TrimSpace(key), "SHA1", 6, 30
	if len(secret) >= 10 && strings.EqualFold(secret[:10], "otpauth://") {
		u, err := url.Parse(secret)
		if err != nil || !strings.EqualFold(u.Host, "totp") {
			return "", 0, errKey
		}
		q := u.Query()
		secret = q.Get("secret")
		if v := q.Get("algorithm"); v != "" {
			algorithm = strings.ToUpper(strings.ReplaceAll(v, "-", ""))
		}
		for name, to := range map[string]*int{"digits": &digits, "period": &period} {
			if v := q.Get(name); v != "" {
				if *to, err = strconv.Atoi(v); err != nil {
					return "", 0, errKey
				}
			}
		}
	}
	var h func() hash.Hash
	switch algorithm {
	case "SHA1":
		h = sha1.New
	case "SHA256":
		h = sha256.New
	case "SHA512":
		h = sha512.New
	}
	if h == nil || digits < 6 || digits > 8 || period < 1 || period > 3600 {
		return "", 0, errKey
	}
	secret = strings.ToUpper(strings.NewReplacer(" ", "", "-", "", "_", "", "\t", "", "\n", "").Replace(secret))
	k, err := base32.StdEncoding.WithPadding(base32.NoPadding).DecodeString(strings.TrimRight(secret, "="))
	if err != nil || len(k) == 0 {
		return "", 0, errKey
	}

	t, p := now.Unix(), int64(period)
	mac := hmac.New(h, k)
	mac.Write(binary.BigEndian.AppendUint64(nil, uint64(t/p)))
	sum := mac.Sum(nil)
	o := sum[len(sum)-1] & 15
	n := binary.BigEndian.Uint32(sum[o:]) & 0x7fffffff
	mod := uint32(1)
	for range digits {
		mod *= 10
	}
	return fmt.Sprintf("%0*d", digits, n%mod), int(p - t%p), nil
}
