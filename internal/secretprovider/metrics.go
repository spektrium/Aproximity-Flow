package secretprovider

import "sync/atomic"

// Metrics holds low-cardinality counters. Labels never include secret names or paths.
type Metrics struct {
	ResolutionRequests atomic.Int64
	ResolutionFailures atomic.Int64
	AuthFailures       atomic.Int64
	TokenRefresh       atomic.Int64
	RateLimited        atomic.Int64
	Timeouts           atomic.Int64
	LatencyMillis      atomic.Int64
}

func (m *Metrics) Snapshot() map[string]int64 {
	if m == nil {
		return map[string]int64{}
	}
	return map[string]int64{
		"resolution_requests": m.ResolutionRequests.Load(),
		"resolution_failures": m.ResolutionFailures.Load(),
		"auth_failures":       m.AuthFailures.Load(),
		"token_refresh":       m.TokenRefresh.Load(),
		"rate_limited":        m.RateLimited.Load(),
		"timeouts":            m.Timeouts.Load(),
		"latency_millis":      m.LatencyMillis.Load(),
	}
}

func (m *Metrics) observe(err error, started int64) {
	if m == nil {
		return
	}
	m.ResolutionRequests.Add(1)
	if started > 0 {
		m.LatencyMillis.Add(started)
	}
	if err == nil {
		return
	}
	m.ResolutionFailures.Add(1)
	switch categoryOf(err) {
	case CategoryAuthFailed:
		m.AuthFailures.Add(1)
	case CategoryRateLimited:
		m.RateLimited.Add(1)
	case CategoryTimeout:
		m.Timeouts.Add(1)
	}
}
