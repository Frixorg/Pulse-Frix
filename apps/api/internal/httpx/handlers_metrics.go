package httpx

import (
	"encoding/json"
	"net/http"
	"strings"
	"time"

	"github.com/frix-me/pulse/api/internal/metricsproxy"
)

// promTemplates maps the core friendly metric names to PromQL for the optional
// Prometheus backend. The full valid set (incl. derived series) is validMetric.
var promTemplates = map[string]string{
	"cpu":     `100 - (avg by (instance) (rate(node_cpu_seconds_total{mode="idle",instance="%s"}[5m])) * 100)`,
	"memory":  `(1 - (node_memory_MemAvailable_bytes{instance="%s"} / node_memory_MemTotal_bytes{instance="%s"})) * 100`,
	"disk":    `100 - (node_filesystem_avail_bytes{instance="%s",mountpoint="/"} / node_filesystem_size_bytes{instance="%s",mountpoint="/"} * 100)`,
	"network": `rate(node_network_receive_bytes_total{instance="%s"}[5m])`,
	"load":    `node_load1{instance="%s"}`,
}

// rateFields are cumulative counters — the series is their per-second rate.
var rateFields = map[string]func(sampleShape) float64{
	"network":    func(s sampleShape) float64 { return float64(s.NetRxBytes) },
	"net_in":     func(s sampleShape) float64 { return float64(s.NetRxBytes) },
	"net_out":    func(s sampleShape) float64 { return float64(s.NetTxBytes) },
	"disk_read":  func(s sampleShape) float64 { return float64(s.DiskReadBytes) },
	"disk_write": func(s sampleShape) float64 { return float64(s.DiskWriteBytes) },
}

// sampleShape is the subset of the agent's metrics sample the charts need.
type sampleShape struct {
	Timestamp      time.Time `json:"timestamp"`
	CPUPercent     float64   `json:"cpu_percent"`
	CPUUserPct     float64   `json:"cpu_user_pct"`
	CPUSystemPct   float64   `json:"cpu_system_pct"`
	CPUIowaitPct   float64   `json:"cpu_iowait_pct"`
	Load1          float64   `json:"load1"`
	Load5          float64   `json:"load5"`
	Load15         float64   `json:"load15"`
	MemUsedBytes   uint64    `json:"mem_used_bytes"`
	MemTotalBytes  uint64    `json:"mem_total_bytes"`
	MemAvailBytes  uint64    `json:"mem_avail_bytes"`
	SwapUsed       uint64    `json:"swap_used_bytes"`
	SwapTotal      uint64    `json:"swap_total_bytes"`
	NetRxBytes     uint64    `json:"net_rx_bytes"`
	NetTxBytes     uint64    `json:"net_tx_bytes"`
	DiskUsedBytes  uint64    `json:"disk_used_bytes"`
	DiskTotalBytes uint64    `json:"disk_total_bytes"`
	DiskReadBytes  uint64    `json:"disk_read_bytes"`
	DiskWriteBytes uint64    `json:"disk_write_bytes"`
}

func validMetric(m string) bool {
	if _, ok := rateFields[m]; ok {
		return true
	}
	switch m {
	case "cpu", "cpu_user", "cpu_system", "cpu_iowait",
		"memory", "swap", "disk", "load", "load5", "load15":
		return true
	}
	return false
}

// maxChartPoints caps every series; longer ranges are downsampled in the store.
const maxChartPoints = 1500

// handleMetrics serves one or more metrics (query=cpu,memory,...) in a single
// response, so the Metrics page reads the history once instead of once per
// panel. Each returned series is named after its metric.
func (s *Server) handleMetrics(w http.ResponseWriter, r *http.Request) {
	p := s.principal(r)
	srv, err := s.store.GetServer(p.OrgID, r.PathValue("id"))
	if err != nil {
		Fail(w, r, http.StatusNotFound, CodeNotFound, "server not found")
		return
	}

	query := r.URL.Query().Get("query")
	if query == "" {
		query = "cpu"
	}
	metrics := strings.Split(query, ",")
	for _, m := range metrics {
		if !validMetric(m) {
			Fail(w, r, http.StatusBadRequest, CodeValidation, "unknown metric")
			return
		}
	}
	rangeTok := r.URL.Query().Get("range")
	if rangeTok == "" {
		rangeTok = "1h"
	}
	dur, step := metricsproxy.RangeFor(rangeTok)
	end := time.Now()
	start := end.Add(-dur)

	// 1) Prefer the agent's ingested history — works in cloud with no Prometheus.
	hist := s.historySeries(p.OrgID, srv.ServerID, metrics, start)
	out := []metricsproxy.Series{}
	degraded := false
	for _, metric := range metrics {
		if series, ok := hist[metric]; ok {
			out = append(out, series)
			continue
		}
		// 2) Prometheus, if configured and this is a core metric.
		if promQL, ok := buildPromQL(metric, srv.ServerID); ok {
			if series, err := s.metrics.QueryRange(r.Context(), promQL, start, end, step); err == nil && len(series) > 0 {
				series[0].Name, series[0].Unit = metric, metricUnit(metric)
				out = append(out, series[0])
				continue
			}
		}
		// 3) Last resort: the single latest stored sample.
		if fallback := s.latestSampleSeries(p.OrgID, srv.ServerID, metric); fallback != nil {
			out = append(out, fallback...)
			degraded = true
		}
	}
	JSON(w, http.StatusOK, map[string]any{"series": out, "degraded": degraded})
}

func buildPromQL(metric, instance string) (string, bool) {
	tmpl, ok := promTemplates[metric]
	if !ok {
		return "", false
	}
	return strings.ReplaceAll(tmpl, "%s", instance), true
}

// historySeries builds real time series from the agent's ingested samples,
// parsing each stored sample once for every requested metric. Cumulative
// counters (rateFields) become a per-second rate; the rest are the
// instantaneous values.
func (s *Server) historySeries(orgID, serverID string, metrics []string, since time.Time) map[string]metricsproxy.Series {
	rows, err := s.store.QueryMetricHistory(orgID, serverID, since, maxChartPoints)
	if err != nil || len(rows) == 0 {
		return nil
	}
	smps := make([]sampleShape, 0, len(rows))
	times := make([]time.Time, 0, len(rows))
	for _, row := range rows {
		var smp sampleShape
		if json.Unmarshal(row.Sample, &smp) != nil {
			continue
		}
		smps = append(smps, smp)
		times = append(times, row.TS)
	}

	out := map[string]metricsproxy.Series{}
	for _, metric := range metrics {
		pts := make([]metricsproxy.Point, 0, len(smps))
		if rateFn, isRate := rateFields[metric]; isRate {
			for i := 1; i < len(smps); i++ {
				prev, cur := rateFn(smps[i-1]), rateFn(smps[i])
				if dt := times[i].Sub(times[i-1]).Seconds(); dt > 0 && cur >= prev {
					pts = append(pts, metricsproxy.Point{T: float64(times[i].Unix()), V: roundTo2((cur - prev) / dt)})
				}
			}
		} else {
			for i, smp := range smps {
				if v, ok := instantValue(metric, smp); ok {
					pts = append(pts, metricsproxy.Point{T: float64(times[i].Unix()), V: roundTo2(v)})
				}
			}
		}
		if len(pts) > 0 {
			out[metric] = metricsproxy.Series{Name: metric, Unit: metricUnit(metric), Points: decimate(pts, maxChartPoints)}
		}
	}
	return out
}

func (s *Server) latestSampleSeries(orgID, serverID, metric string) []metricsproxy.Series {
	raw, err := s.store.GetMetrics(orgID, serverID)
	if err != nil {
		return nil
	}
	var smp sampleShape
	if json.Unmarshal(raw, &smp) != nil {
		return nil
	}
	v, ok := instantValue(metric, smp)
	if !ok {
		return nil // rate metrics need at least two points
	}
	t := float64(smp.Timestamp.Unix())
	return []metricsproxy.Series{{
		Name:   metric,
		Unit:   metricUnit(metric),
		Points: []metricsproxy.Point{{T: t, V: roundTo2(v)}},
	}}
}

func pct(a, b uint64) float64 {
	if b == 0 {
		return 0
	}
	return float64(a) / float64(b) * 100
}

// instantValue returns the instantaneous value for non-rate metrics.
func instantValue(metric string, s sampleShape) (float64, bool) {
	switch metric {
	case "cpu":
		return s.CPUPercent, true
	case "cpu_user":
		return s.CPUUserPct, true
	case "cpu_system":
		return s.CPUSystemPct, true
	case "cpu_iowait":
		return s.CPUIowaitPct, true
	case "memory":
		return pct(s.MemUsedBytes, s.MemTotalBytes), true
	case "swap":
		return pct(s.SwapUsed, s.SwapTotal), true
	case "disk":
		return pct(s.DiskUsedBytes, s.DiskTotalBytes), true
	case "load":
		return s.Load1, true
	case "load5":
		return s.Load5, true
	case "load15":
		return s.Load15, true
	}
	return 0, false
}

func metricUnit(metric string) string {
	switch metric {
	case "cpu", "cpu_user", "cpu_system", "cpu_iowait", "memory", "swap", "disk":
		return "%"
	case "network", "net_in", "net_out", "disk_read", "disk_write":
		return "B/s"
	default:
		return ""
	}
}

func roundTo2(f float64) float64 { return float64(int64(f*100+0.5)) / 100 }

// decimate reduces points to at most max by even striding, keeping first & last.
func decimate(pts []metricsproxy.Point, max int) []metricsproxy.Point {
	if max <= 0 || len(pts) <= max {
		return pts
	}
	out := make([]metricsproxy.Point, 0, max)
	stride := float64(len(pts)-1) / float64(max-1)
	for i := 0; i < max; i++ {
		idx := int(float64(i)*stride + 0.5)
		if idx >= len(pts) {
			idx = len(pts) - 1
		}
		out = append(out, pts[idx])
	}
	return out
}
