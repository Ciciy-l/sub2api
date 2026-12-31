package smartkey

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"fmt"
	"net/http"
	"strings"
	"sync/atomic"
	"time"

	"github.com/tidwall/gjson"
)

// Workers on the same installation can compare short-lived pseudonyms without
// persisting a second secret. Only a domain-separated subkey is held here.
var reportingKey atomic.Pointer[[32]byte]

func ConfigureReportingKey(secret string) {
	key := new([32]byte)
	if secret == "" {
		_, _ = rand.Read(key[:])
	} else {
		mac := hmac.New(sha256.New, []byte(secret))
		_, _ = mac.Write([]byte("leyia/smartkey/conversation/v1"))
		mac.Sum(key[:0])
	}
	reportingKey.Store(key)
}

// Identity uses the gateway's validated header selection. Conflicting repeats
// cannot establish identity. The two fallback fields are affinity hints only.
func Identity(headers http.Header, explicit string, body []byte, key int64, model string, at time.Time) (pin, tag string) {
	value := explicit
	if value != "" {
		if strings.Contains(value, ",") {
			return "", ""
		}
		for _, name := range []string{"Session-Id", "session_id", "conversation_id", "X-Session-Affinity", "X-Session-Id", "X-OpenCode-Session", "X-Conversation-ID", "X-Claude-Code-Session-Id", "X-Grok-Conv-Id"} {
			values := headers.Values(name)
			if len(values) < 2 || strings.TrimSpace(values[0]) != value {
				continue
			}
			for _, raw := range values[1:] {
				if other := strings.TrimSpace(raw); other != "" && other != value {
					return "", ""
				}
			}
		}
		if secret := reportingKey.Load(); secret != nil {
			mac := hmac.New(sha256.New, secret[:])
			fmt.Fprintf(mac, "%s:%d:%d:%s:%s", at.UTC().Format(time.DateOnly), key, len(model), model, value)
			tag = fmt.Sprintf("%x", mac.Sum(nil))
		}
	} else {
		for _, field := range []string{"prompt_cache_key", "metadata.user_id"} {
			if hint := gjson.GetBytes(body, field).String(); hint != "" && len(hint) <= 512 {
				value = hint
				break
			}
		}
	}
	if value == "" {
		return "", ""
	}
	// A cache hint matching a header verbatim must not inherit its binding.
	return fmt.Sprintf("%x", sha256.Sum256([]byte(fmt.Sprintf("%d:%d:%s:%t:%s", key, len(model), model, explicit != "", value)))), tag
}
