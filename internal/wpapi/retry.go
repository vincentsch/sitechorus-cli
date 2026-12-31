package wpapi

import (
	"context"
	"crypto/x509"
	"errors"
	"math/rand/v2"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

const (
	defaultMaxAttempts = 3
	backoffBase        = 500 * time.Millisecond
	backoffCap         = 4 * time.Second
	// maxRetryAfter is the longest server-requested wait the client sits out.
	// A longer Retry-After is reported instead of waited for.
	maxRetryAfter = 30 * time.Second
)

// backoffWait is the wait before retry n (1-based), with jitter: about 0.5 s,
// then 1 s, then 2 s, never more than 4 s.
func backoffWait(retry int, jitter func(time.Duration) time.Duration) time.Duration {
	wait := backoffBase
	for i := 1; i < retry && wait < backoffCap; i++ {
		wait *= 2
	}
	if wait > backoffCap {
		wait = backoffCap
	}
	if jitter != nil {
		wait = jitter(wait)
	}
	if wait > backoffCap {
		wait = backoffCap
	}
	return wait
}

// randomJitter adds up to a quarter of the wait so parallel calls do not
// retry at the same moment.
func randomJitter(wait time.Duration) time.Duration {
	if wait <= 0 {
		return wait
	}
	return wait + time.Duration(rand.Int64N(int64(wait/4)+1))
}

// retryAfter reads a usable Retry-After header: delay seconds or an HTTP
// date, no longer than maxRetryAfter.
func retryAfter(h http.Header, now time.Time) (time.Duration, bool) {
	v := strings.TrimSpace(h.Get("Retry-After"))
	if v == "" {
		return 0, false
	}
	var wait time.Duration
	if secs, err := strconv.Atoi(v); err == nil {
		if secs < 0 {
			return 0, false
		}
		wait = time.Duration(secs) * time.Second
	} else if t, err := http.ParseTime(v); err == nil {
		wait = t.Sub(now)
		if wait < 0 {
			wait = 0
		}
	} else {
		return 0, false
	}
	if wait > maxRetryAfter {
		return 0, false
	}
	return wait, true
}

func retryableStatus(status int) bool {
	switch status {
	case http.StatusInternalServerError, http.StatusBadGateway, http.StatusServiceUnavailable, http.StatusGatewayTimeout:
		return true
	}
	return false
}

// retryableTransport reports whether a transport failure is worth another
// try. Cancellation, certificate problems and refused redirects are final.
func retryableTransport(err error) bool {
	if err == nil || errors.Is(err, context.Canceled) || errors.Is(err, errUnsafeRedirect) {
		return false
	}
	var certUnknown x509.UnknownAuthorityError
	var certInvalid x509.CertificateInvalidError
	var certHostname x509.HostnameError
	if errors.As(err, &certUnknown) || errors.As(err, &certInvalid) || errors.As(err, &certHostname) {
		return false
	}
	var dnsErr *net.DNSError
	if errors.As(err, &dnsErr) && dnsErr.IsNotFound {
		return false
	}
	var urlErr *url.Error
	if errors.As(err, &urlErr) {
		err = urlErr.Err
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return true
	}
	var netErr net.Error
	if errors.As(err, &netErr) {
		return true
	}
	lower := strings.ToLower(err.Error())
	return strings.Contains(lower, "connection reset") || strings.Contains(lower, "eof") ||
		strings.Contains(lower, "connection refused") || strings.Contains(lower, "server closed")
}

// sleepContext waits for d or until ctx ends.
func sleepContext(ctx context.Context, d time.Duration) error {
	if d <= 0 {
		return ctx.Err()
	}
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}
