package smartkey

import "net/http"

// Terminal describes only the final client-visible result. Upstream attempts
// (including failures recovered by the gateway) must never be passed here.
type Terminal struct {
	Wire, Marked, Captured             int
	HasMarker, RequestScoped, Canceled bool
}

// Status is for routing history and feedback only. Never change the wire status.
func (t Terminal) Status() int {
	if t.Canceled {
		return 499
	}
	if t.Wire < 200 || t.Wire >= 300 {
		return t.Wire
	}
	if !t.HasMarker && t.Captured == 0 && !t.RequestScoped {
		return t.Wire
	}
	// Prefer explicit request attribution. A generic fallback frame must not
	// turn a client error (including a quota rejection) into a breaker strike.
	for _, code := range []int{t.Marked, t.Captured} {
		if code >= 400 && code < 500 {
			return code
		}
	}
	if t.RequestScoped {
		return http.StatusBadRequest
	}
	for _, code := range []int{t.Captured, t.Marked} {
		if code >= 500 && code < 600 {
			return code
		}
	}
	return http.StatusBadGateway
}
