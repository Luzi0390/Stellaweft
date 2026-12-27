package client

import (
	"crypto/tls"
	"errors"
	"fmt"
	"net"
	"runtime"
	"syscall"

	"stellaweft/internal/shared"
)

func networkCode(err error) string {
	var timeout net.Error
	var cert *tls.CertificateVerificationError
	var dns *net.DNSError
	switch {
	case errors.As(err, &cert):
		return "tls_untrusted"
	case errors.As(err, &timeout) && timeout.Timeout():
		return "request_timeout"
	case errors.As(err, &dns):
		return "dns_failed"
	case errors.Is(err, syscall.ECONNREFUSED) || (runtime.GOOS == "windows" && errors.Is(err, syscall.Errno(10061))):
		return "connection_refused"
	default:
		return "network_error"
	}
}

func clientError(stage, code string) error {
	return fmt.Errorf("%s: %s (suggestion=%s, retryable=%t)", stage, code, shared.Suggestions[code], shared.Retryable(code))
}
