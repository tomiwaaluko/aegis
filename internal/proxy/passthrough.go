package proxy

import (
	"net/http"
	"net/http/httputil"
	"net/url"
)

// NewPassthrough returns an unprotected reverse proxy used as the A/B baseline.
func NewPassthrough(backendURL string) (http.Handler, error) {
	u, err := url.Parse(backendURL)
	if err != nil {
		return nil, err
	}
	return httputil.NewSingleHostReverseProxy(u), nil
}
