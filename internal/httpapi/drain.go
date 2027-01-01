package httpapi

import (
	"net/http"
	"sync/atomic"
)

// Drainer lets an instance leave a load balancer without dropping anybody. A proxy
// keeps connections open and reuses them; closing one at the wrong moment loses the
// request on it, and a lost POST cannot be repeated safely. So after Leave every
// answer asks the proxy to hang up by itself, and the health check fails.
type Drainer struct {
	http.Handler
	leaving atomic.Bool
}

func (d *Drainer) Leave() { d.leaving.Store(true) }

func (d *Drainer) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if d.leaving.Load() {
		w.Header().Set("Connection", "close")
		if r.URL.Path == "/healthz" {
			http.Error(w, "shutting down", http.StatusServiceUnavailable)
			return
		}
	}
	d.Handler.ServeHTTP(w, r)
}
