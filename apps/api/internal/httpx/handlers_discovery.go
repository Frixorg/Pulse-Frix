package httpx

import (
	"encoding/json"
	"net/http"
	"strings"
	"time"
)

// The API consumes the agent's redacted discovery snapshot (see
// agent/internal/model). These types mirror that JSON so the API can derive
// service/container/domain/security views without a shared Go module.

type agentPort struct {
	Host      int    `json:"host,omitempty"`
	Container int    `json:"container,omitempty"`
	Protocol  string `json:"protocol"`
	Address   string `json:"address,omitempty"`
	State     string `json:"state,omitempty"`
}

type agentResource struct {
	Type       string            `json:"type"`
	ID         string            `json:"id"`
	Name       string            `json:"name"`
	Status     string            `json:"status,omitempty"`
	Health     string            `json:"health,omitempty"`
	Labels     map[string]string `json:"labels,omitempty"`
	Attributes map[string]any    `json:"attributes,omitempty"`
	Ports      []agentPort       `json:"ports,omitempty"`
	Networks   []string          `json:"networks,omitempty"`
	Volumes    []string          `json:"volumes,omitempty"`
	DependsOn  []string          `json:"depends_on,omitempty"`
	DetectedBy string            `json:"detected_by"`
}

// agentDetector reports how one of the agent's detectors did on its last run.
type agentDetector struct {
	ID         string `json:"id"`
	Name       string `json:"name"`
	Version    string `json:"version"`
	Available  bool   `json:"available"`
	Reason     string `json:"reason,omitempty"`
	Count      int    `json:"count"`
	DurationMS int64  `json:"duration_ms"`
	Error      string `json:"error,omitempty"`
}

type agentTopology struct {
	Nodes []map[string]any `json:"nodes"`
	Edges []map[string]any `json:"edges"`
}

type agentSnapshot struct {
	InstallationID string          `json:"installation_id"`
	ServerID       string          `json:"server_id"`
	Hostname       string          `json:"hostname"`
	GeneratedAt    time.Time       `json:"generated_at"`
	DurationMS     int64           `json:"duration_ms"`
	Detectors      []agentDetector `json:"detectors"`
	Resources      []agentResource `json:"resources"`
	Topology       *agentTopology  `json:"topology,omitempty"`
	AgentVersion   string          `json:"agent_version"`
	BesideAPI      bool            `json:"beside_api"`
}

// loadSnapshot fetches and parses the latest discovery snapshot for a server,
// resolving the internal server row to its public server_id first (org-scoped).
func (s *Server) loadSnapshot(orgID, serverRowID string) (*agentSnapshot, error) {
	srv, err := s.store.GetServer(orgID, serverRowID)
	if err != nil {
		return nil, err
	}
	raw, err := s.store.GetDiscovery(orgID, srv.ServerID)
	if err != nil {
		return nil, err
	}
	var snap agentSnapshot
	if err := json.Unmarshal(raw, &snap); err != nil {
		return nil, err
	}
	return &snap, nil
}

func (s *Server) resourcesOfType(snap *agentSnapshot, types ...string) []agentResource {
	want := map[string]bool{}
	for _, t := range types {
		want[t] = true
	}
	var out []agentResource
	for _, r := range snap.Resources {
		if want[r.Type] {
			out = append(out, r)
		}
	}
	return out
}

func (s *Server) handleDiscovery(w http.ResponseWriter, r *http.Request) {
	p := s.principal(r)
	snap, err := s.loadSnapshot(p.OrgID, r.PathValue("id"))
	if err != nil {
		Fail(w, r, http.StatusNotFound, CodeNotFound, "no discovery data for this server yet")
		return
	}
	JSON(w, http.StatusOK, snap)
}

func (s *Server) handleTopology(w http.ResponseWriter, r *http.Request) {
	p := s.principal(r)
	snap, err := s.loadSnapshot(p.OrgID, r.PathValue("id"))
	if err != nil {
		Fail(w, r, http.StatusNotFound, CodeNotFound, "no topology data yet")
		return
	}
	if snap.Topology == nil {
		JSON(w, http.StatusOK, agentTopology{Nodes: []map[string]any{}, Edges: []map[string]any{}})
		return
	}
	// A server where nothing is connected reports null, not an empty list.
	topo := *snap.Topology
	if topo.Nodes == nil {
		topo.Nodes = []map[string]any{}
	}
	if topo.Edges == nil {
		topo.Edges = []map[string]any{}
	}
	JSON(w, http.StatusOK, topo)
}

func (s *Server) handleServices(w http.ResponseWriter, r *http.Request) {
	p := s.principal(r)
	snap, err := s.loadSnapshot(p.OrgID, r.PathValue("id"))
	if err != nil {
		Fail(w, r, http.StatusNotFound, CodeNotFound, "no services discovered yet")
		return
	}
	services := s.resourcesOfType(snap, "docker_container", "database", "nginx_vhost",
		"apache_vhost", "caddy_site", "traefik_router", "haproxy_frontend",
		"reverse_proxy", "application", "systemd_unit", "initd_service", "existing_monitoring")
	JSON(w, http.StatusOK, Page{Data: services})
}

func (s *Server) handleContainers(w http.ResponseWriter, r *http.Request) {
	p := s.principal(r)
	snap, err := s.loadSnapshot(p.OrgID, r.PathValue("id"))
	if err != nil {
		Fail(w, r, http.StatusNotFound, CodeNotFound, "no containers discovered yet")
		return
	}
	JSON(w, http.StatusOK, Page{Data: s.resourcesOfType(snap, "docker_container")})
}

func (s *Server) handleDatabases(w http.ResponseWriter, r *http.Request) {
	p := s.principal(r)
	snap, err := s.loadSnapshot(p.OrgID, r.PathValue("id"))
	if err != nil {
		Fail(w, r, http.StatusNotFound, CodeNotFound, "no databases discovered yet")
		return
	}
	JSON(w, http.StatusOK, Page{Data: s.databases(snap)})
}

// databases lists every database in a snapshot, each exactly once.
func (s *Server) databases(snap *agentSnapshot) []agentResource {
	out := s.resourcesOfType(snap, "database")
	// Also derive databases from Docker container images — this covers
	// containerised engines on any (or no published) port, which the
	// host-port detector alone misses.
	for _, c := range s.resourcesOfType(snap, "docker_container") {
		image, _ := c.Attributes["image"].(string)
		engine := dbEngineFromImage(image)
		if engine == "" {
			continue
		}
		attrs := map[string]any{"engine": engine, "image": image, "container": c.Name, "workload": "container"}
		for _, k := range []string{"cpu_percent", "memory_bytes", "memory_limit", "net_rx_bytes",
			"net_tx_bytes", "compose_project", "blank_password", "weak_credentials"} {
			if v, ok := c.Attributes[k]; ok {
				attrs[k] = v
			}
		}
		if v, ok := c.Attributes["status"]; ok {
			attrs["container_status"] = v
		}
		// A container that publishes its port is found twice, once by port and
		// once by image. Describe it once, with everything both sides know.
		if i := matchDetectedDatabase(out, c, engine); i >= 0 {
			for k, v := range attrs {
				out[i].Attributes[k] = v
			}
			out[i].Name, out[i].Status, out[i].Health = c.Name, c.Status, c.Health
			out[i].Ports, out[i].Networks, out[i].Volumes = c.Ports, c.Networks, c.Volumes
			continue
		}
		attrs["exposure"] = "container"
		out = append(out, agentResource{
			Type: "database", ID: "dbc:" + c.Name, Name: c.Name,
			Status: c.Status, Health: c.Health, DetectedBy: "docker",
			Ports: c.Ports, Networks: c.Networks, Volumes: c.Volumes, Attributes: attrs,
		})
	}
	if out == nil {
		out = []agentResource{}
	}
	return out
}

// matchDetectedDatabase finds the port-detected database that a container is,
// by container id or by the host port it publishes. It returns -1 for none.
func matchDetectedDatabase(dbs []agentResource, c agentResource, engine string) int {
	short := strings.TrimPrefix(c.ID, "container:")
	for i, d := range dbs {
		if d.DetectedBy != "databases" || d.Attributes == nil || d.Attributes["container"] != nil {
			continue
		}
		detected, _ := d.Attributes["engine"].(string)
		if detected == "sqlite" {
			continue // a file some process opened, not a server
		}
		if id, _ := d.Attributes["container_id"].(string); id != "" && short != "" {
			if strings.HasPrefix(id, short) {
				return i
			}
			continue
		}
		// mysql and mariadb answer on each other's ports.
		pair := detected + "/" + engine
		same := detected == engine || pair == "mysql/mariadb" || pair == "mariadb/mysql"
		if !same || c.Status != "running" {
			continue
		}
		for _, dp := range d.Ports {
			for _, cp := range c.Ports {
				if dp.Host != 0 && dp.Host == cp.Host {
					return i
				}
			}
		}
	}
	return -1
}

// dbEngineFromImage maps a Docker image reference to a database engine, or "".
func dbEngineFromImage(image string) string {
	img := strings.ToLower(image)
	switch {
	case strings.Contains(img, "postgres"), strings.Contains(img, "pgvector"),
		strings.Contains(img, "timescale"), strings.Contains(img, "postgis"):
		return "postgresql"
	case strings.Contains(img, "mariadb"):
		return "mariadb"
	case strings.Contains(img, "mysql"), strings.Contains(img, "percona"):
		return "mysql"
	case strings.Contains(img, "valkey"), strings.Contains(img, "keydb"), strings.Contains(img, "redis"):
		return "redis"
	case strings.Contains(img, "mongo"):
		return "mongodb"
	case strings.Contains(img, "memcached"):
		return "memcached"
	case strings.Contains(img, "opensearch"), strings.Contains(img, "elasticsearch"):
		return "elasticsearch"
	case strings.Contains(img, "clickhouse"):
		return "clickhouse"
	case strings.Contains(img, "cockroach"):
		return "cockroachdb"
	case strings.Contains(img, "scylla"), strings.Contains(img, "cassandra"):
		return "cassandra"
	case strings.Contains(img, "influxdb"):
		return "influxdb"
	case strings.Contains(img, "rabbitmq"):
		return "rabbitmq"
	case strings.Contains(img, "neo4j"):
		return "neo4j"
	case strings.Contains(img, "couchdb"):
		return "couchdb"
	case strings.Contains(img, "surrealdb"):
		return "surrealdb"
	}
	return ""
}

func (s *Server) handleApplications(w http.ResponseWriter, r *http.Request) {
	p := s.principal(r)
	snap, err := s.loadSnapshot(p.OrgID, r.PathValue("id"))
	if err != nil {
		Fail(w, r, http.StatusNotFound, CodeNotFound, "no applications discovered yet")
		return
	}
	JSON(w, http.StatusOK, Page{Data: s.resourcesOfType(snap, "application")})
}
