package scanner

import (
	"context"
	"fmt"
	"sort"
	"strings"
)

// emitFunc records a finding; logFunc writes a line to the live console.
type (
	emitFunc func(Finding)
	logFunc  func(level, msg string)
	// runFunc returns how many things it could look at. Zero means the check
	// says nothing about this server, which is not the same as passing.
	runFunc func(ctx context.Context, in *Input, emit emitFunc, log logFunc) int
)

// checkDef is catalogue metadata plus the runner that produces findings.
type checkDef struct {
	meta Check
	unit string // what is counted, e.g. "container"
	none string // why there was nothing to look at
	run  runFunc
}

const (
	noSSH        = "Pulse could not read the SSH settings"
	noContainers = "No containers found"
	noPorts      = "Pulse could not list the open ports"
)

// passiveChecks reason purely over the discovery snapshot — no network, always
// safe to run. They cover the host/config surface the agent already sees.
func passiveChecks() []checkDef {
	return []checkDef{
		{
			meta: Check{ID: "ssh-login", Category: "access", Kind: KindPassive, Name: "SSH login", OWASP: owaspA07,
				Description: "Who can log in over SSH, and with what"},
			none: noSSH, run: runSSHLogin,
		},
		{
			meta: Check{ID: "ssh-crypto", Category: "access", Kind: KindPassive, Name: "SSH encryption", OWASP: owaspA02,
				Description: "Outdated ciphers the SSH server still accepts"},
			none: noSSH, run: runSSHCrypto,
		},
		{
			meta: Check{ID: "shared-keys", Category: "access", Kind: KindPassive, Name: "Shared SSH keys", OWASP: owaspA07,
				Description: "One key that opens several accounts"},
			unit: "key list", none: "Pulse could not read the authorized keys", run: runSharedKeys,
		},
		{
			meta: Check{ID: "passwords", Category: "access", Kind: KindPassive, Name: "Default and empty passwords", OWASP: owaspA07,
				Description: "Well-known or empty passwords given to containers"},
			unit: "container", none: noContainers, run: runPasswords,
		},
		{
			meta: Check{ID: "databases", Category: "network", Kind: KindPassive, Name: "Databases", OWASP: owaspA05,
				Description: "Databases that listen beyond this server"},
			unit: "database", none: "No databases found", run: runDatabases,
		},
		{
			meta: Check{ID: "docker-api", Category: "network", Kind: KindPassive, Name: "Docker API", OWASP: owaspA05,
				Description: "Remote control of Docker, which is control of the server"},
			unit: "port", none: noPorts, run: runDockerAPI,
		},
		{
			meta: Check{ID: "ports", Category: "network", Kind: KindPassive, Name: "Open ports", OWASP: owaspA05,
				Description: "Other services that listen on every address"},
			unit: "port", none: noPorts, run: runPorts,
		},
		{
			meta: Check{ID: "privileged", Category: "containers", Kind: KindPassive, Name: "Isolation", OWASP: owaspA05,
				Description: "Containers that can reach through to the server"},
			unit: "container", none: noContainers, run: runPrivileged,
		},
		{
			meta: Check{ID: "docker-socket", Category: "containers", Kind: KindPassive, Name: "Docker socket", OWASP: owaspA05,
				Description: "Containers that can control Docker itself"},
			unit: "container", none: noContainers, run: runDockerSocket,
		},
		{
			meta: Check{ID: "memory-limits", Category: "containers", Kind: KindPassive, Name: "Memory limits", OWASP: owaspA04,
				Description: "Containers that could use up all memory"},
			unit: "container", none: "No memory figures yet", run: runMemoryLimits,
		},
		{
			meta: Check{ID: "images", Category: "containers", Kind: KindPassive, Name: "Image versions", OWASP: owaspA06,
				Description: "Images that can change without notice"},
			unit: "container", none: noContainers, run: runImages,
		},
		{
			meta: Check{ID: "certificate-files", Category: "encryption", Kind: KindPassive, Name: "Certificate files", OWASP: owaspA02,
				Description: "Certificates on this server that ran out"},
			unit: "certificate", none: "No certificate files found", run: runCertificateFiles,
		},
	}
}

func runSSHLogin(_ context.Context, in *Input, emit emitFunc, _ logFunc) int {
	list := in.resourcesOfType("ssh_config")
	for _, cfg := range list {
		at := cfg.Attributes
		// The agent resolves this with sshd's own first-match-wins rules. Older
		// agents send only the raw directive, where an ABSENT value still means
		// yes.
		passwords := attrString(at, "password_authentication") != "no"
		if v, ok := at["password_login_available"].(bool); ok {
			passwords = v
		}
		root := attrString(at, "permit_root_login") == "yes"

		if passwords && attrString(at, "permit_empty_passwords") == "yes" {
			emit(Finding{
				ID: "ssh-empty", Severity: SeverityCritical, CWE: "CWE-258", Certain: true,
				Title:          "SSH lets accounts in without a password",
				Detail:         "Any account that has no password set can be used by anyone on the internet.",
				Evidence:       from("PermitEmptyPasswords yes", at, "permit_empty_passwords_source"),
				Recommendation: "Turn this off now. It has no effect on people who log in with a key.",
				Fix:            sshFix("PermitEmptyPasswords no"),
			})
		}
		switch {
		case root && passwords:
			emit(Finding{
				ID: "ssh-root-password", Severity: SeverityHigh, CWE: "CWE-307", Certain: true,
				Title:    "Anyone can try to guess the root password",
				Detail:   "SSH accepts root with a password. Bots try this all day, and one correct guess gives them the whole server.",
				Evidence: from("PermitRootLogin yes, passwords accepted", at, "permit_root_login_source"),
				Recommendation: "First log in with an SSH key and keep that session open. Then switch passwords off and check in a " +
					"second terminal that you still get in before you close the first.",
				Fix: sshFix("PermitRootLogin prohibit-password", "PasswordAuthentication no", "KbdInteractiveAuthentication no"),
			})
		case passwords:
			emit(Finding{
				ID: "ssh-password", Severity: SeverityMedium, CWE: "CWE-307", Certain: true,
				Title:    "SSH accepts passwords",
				Detail:   "Passwords can be guessed by trying; keys cannot.",
				Evidence: from("Password login is available", at, "password_authentication_source"),
				Recommendation: "First log in with an SSH key and keep that session open. Then switch passwords off and check in a " +
					"second terminal that you still get in before you close the first.",
				Fix: sshFix("PasswordAuthentication no", "KbdInteractiveAuthentication no"),
			})
		case root:
			emit(Finding{
				ID: "ssh-root", Severity: SeverityInfo, CWE: "CWE-250", Certain: true,
				Title:          "Root can log in directly, with a key",
				Detail:         "Safe as long as the key is. The setting also allows passwords again if those are ever switched back on.",
				Evidence:       from("PermitRootLogin yes", at, "permit_root_login_source"),
				Recommendation: "Say explicitly that root needs a key.",
				Fix:            sshFix("PermitRootLogin prohibit-password"),
			})
		}
	}
	return len(list)
}

// from adds the file a setting came from. On a cloud image that is almost never
// /etc/ssh/sshd_config, and editing the wrong file changes nothing.
func from(what string, m map[string]any, sourceKey string) string {
	if src := attrString(m, sourceKey); src != "" {
		return what + " (set in " + src + ")"
	}
	return what
}

// sshFix writes a drop-in whose name sorts first, because sshd keeps the first
// value it reads.
func sshFix(lines ...string) *Fix {
	const file = "/etc/ssh/sshd_config.d/00-pulse.conf"
	return &Fix{
		Where: "On the server", Shell: true,
		Code:  "printf '" + strings.Join(lines, `\n`) + `\n' | sudo tee ` + file + "\nsudo sshd -t && sudo systemctl reload ssh",
		Check: "sudo sshd -T | grep -iE 'permitroot|passwordauth|permitempty'",
	}
}

func runSSHCrypto(_ context.Context, in *Input, emit emitFunc, _ logFunc) int {
	list := in.resourcesOfType("ssh_config")
	for _, cfg := range list {
		var weak, lines []string
		for _, k := range []struct{ attr, directive string }{{"weak_ciphers", "Ciphers"}, {"weak_macs", "MACs"}, {"weak_kex", "KexAlgorithms"}} {
			if found := attrStrings(cfg.Attributes, k.attr); len(found) > 0 {
				weak = append(weak, found...)
				lines = append(lines, k.directive+" -"+strings.Join(found, ","))
			}
		}
		if len(weak) == 0 {
			continue
		}
		emit(Finding{
			ID: "ssh-crypto", Severity: SeverityLow, CWE: "CWE-327", Certain: true,
			Title:          "SSH still accepts outdated encryption",
			Detail:         "Someone who can listen in on a connection has better odds against these.",
			Evidence:       strings.Join(weak, ", "),
			Recommendation: "Take them off the list. Any SSH client from the last ten years keeps working.",
			Fix:            sshFix(lines...),
		})
	}
	return len(list)
}

func runSharedKeys(_ context.Context, in *Input, emit emitFunc, _ logFunc) int {
	list := in.resourcesOfType("ssh_keys")
	for _, k := range list {
		if attrBool(k.Attributes, "shared") {
			emit(Finding{
				ID: "shared-keys", Severity: SeverityLow, CWE: "CWE-522", Certain: true,
				Title:          "One SSH key opens several accounts",
				Affected:       attrStrings(k.Attributes, "shared_keys"),
				Detail:         "You cannot tell who logged in, and taking the key away locks out every account at once.",
				Recommendation: "Give each account its own key, then remove the shared line from the other authorized_keys files.",
			})
		}
	}
	return len(list)
}

var datastoreImages = []string{"postgres", "postgis", "mysql", "mariadb", "mongo", "redis", "valkey", "rabbitmq", "elasticsearch", "clickhouse", "influxdb", "timescale"}

func isDatastore(image string) bool {
	image = strings.ToLower(image)
	for _, d := range datastoreImages {
		if strings.Contains(image, d) {
			return true
		}
	}
	return false
}

// published reports whether a container port is open on every address.
func published(c Resource) bool {
	for _, p := range c.Ports {
		if p.Host != 0 && (p.Address == "" || p.Address == "0.0.0.0" || p.Address == "::") {
			return true
		}
	}
	return false
}

func runPasswords(_ context.Context, in *Input, emit emitFunc, _ logFunc) int {
	list := in.resourcesOfType("docker_container")
	var open, inside, blank, evidence []string
	for _, c := range list {
		if weak := attrStrings(c.Attributes, "weak_credentials"); len(weak) > 0 {
			if published(c) {
				open = append(open, c.Name)
			} else {
				inside = append(inside, c.Name)
			}
			evidence = append(evidence, c.Name+": "+strings.Join(weak, ", "))
		}
		// An empty variable usually just means the option is not used. On a
		// database it is the actual password.
		if attrBool(c.Attributes, "blank_password") && isDatastore(attrString(c.Attributes, "image")) {
			blank = append(blank, c.Name)
		}
	}
	fix := &Fix{Where: "Make a new one", Shell: true, Code: "openssl rand -base64 32"}
	const change = "Set a new password in the service itself first, then in the container's settings and in whatever connects to it. " +
		"A database keeps its old password when only the variable changes."
	if len(open) > 0 {
		emit(Finding{
			ID: "password-open", Severity: SeverityCritical, CWE: "CWE-1392", Certain: true,
			Title:    "A default password on a service the internet can reach",
			Affected: open, Detail: "Bots try exactly these passwords first.",
			Evidence: strings.Join(evidence, "\n"), Recommendation: change, Fix: fix,
		})
	}
	if len(inside) > 0 {
		emit(Finding{
			ID: "password-inside", Severity: SeverityMedium, CWE: "CWE-1392", Certain: true,
			Title:    "Default passwords in use",
			Affected: inside, Detail: "Not reachable from outside, but any container that gets broken into can walk right in.",
			Evidence: strings.Join(evidence, "\n"), Recommendation: change, Fix: fix,
		})
	}
	if len(blank) > 0 {
		emit(Finding{
			ID: "password-blank", Severity: SeverityHigh, CWE: "CWE-258",
			Title:    "A database may have no password",
			Affected: blank, Detail: "Its password setting is there, but empty.",
			Recommendation: change, Fix: fix,
		})
	}
	return len(list)
}

func runDatabases(_ context.Context, in *Input, emit emitFunc, log logFunc) int {
	list := in.resourcesOfType("database")
	seen := 0
	for _, db := range list {
		exposure := attrString(db.Attributes, "exposure")
		if exposure == "file" {
			continue
		}
		seen++
		if exposure != "public" {
			continue
		}
		port := 0
		if len(db.Ports) > 0 {
			port = db.Ports[0].Host
		}
		log(LogWarn, db.Name+" listens on every address")
		emit(Finding{
			ID: "database-" + db.Name, Severity: SeverityHigh, CWE: "CWE-668", Certain: true,
			Title:          title(db.Name) + " is open to the internet",
			Affected:       []string{fmt.Sprintf("%s · port %d", db.Name, port)},
			Detail:         "It listens on every address, so unless a firewall blocks it, anyone can try to log in.",
			Recommendation: "Let it listen on this server only. Apps on the same server or Docker network keep working; from your own computer, use an SSH tunnel.",
			Fix:            databaseFix(db, port),
			References:     []string{"https://owasp.org/Top10/A05_2021-Security_Misconfiguration/"},
		})
	}
	return seen
}

func databaseFix(db Resource, port int) *Fix {
	check := fmt.Sprintf("sudo ss -ltn | grep :%d", port)
	if attrString(db.Attributes, "workload") == "container" || attrString(db.Attributes, "process") == "docker-proxy" {
		return &Fix{Where: "docker-compose.yml", Code: fmt.Sprintf("ports:\n  - \"127.0.0.1:%d:%d\"", port, port), Check: check}
	}
	switch name := strings.ToLower(db.Name); {
	case strings.Contains(name, "postgres"):
		return &Fix{Where: "postgresql.conf", Code: "listen_addresses = 'localhost'", Check: check}
	case strings.Contains(name, "mysql"), strings.Contains(name, "maria"):
		return &Fix{Where: "mysqld.cnf, under [mysqld]", Code: "bind-address = 127.0.0.1", Check: check}
	case strings.Contains(name, "redis"):
		return &Fix{Where: "redis.conf", Code: "bind 127.0.0.1 ::1\nprotected-mode yes", Check: check}
	case strings.Contains(name, "mongo"):
		return &Fix{Where: "mongod.conf", Code: "net:\n  bindIp: 127.0.0.1", Check: check}
	}
	return &Fix{Where: "On the server", Shell: true, Code: fmt.Sprintf("sudo ufw deny %d/tcp", port), Check: "sudo ufw status"}
}

func title(s string) string {
	if s == "" {
		return s
	}
	return strings.ToUpper(s[:1]) + s[1:]
}

func openPorts(in *Input) (all int, out []Resource) {
	seen := map[string]bool{}
	for _, p := range in.resourcesOfType("listening_port") {
		if len(p.Ports) == 0 {
			continue
		}
		// The same port on IPv4 and IPv6 is one port.
		key := fmt.Sprintf("%d/%s", p.Ports[0].Host, p.Ports[0].Protocol)
		all++
		if attrString(p.Attributes, "exposure") != "public" || seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, p)
	}
	return all, out
}

func runDockerAPI(_ context.Context, in *Input, emit emitFunc, log logFunc) int {
	all, open := openPorts(in)
	for _, p := range open {
		h := p.Ports[0].Host
		if p.Ports[0].Protocol == "udp" || (h != 2375 && h != 2376) {
			continue
		}
		sev, detail := SeverityCritical, "It asks for no password. Whoever finds it can take over the whole server, and bots look for it constantly."
		if h == 2376 {
			sev, detail = SeverityMedium, "This port normally asks for a client certificate. Anyone who has one controls the whole server."
		}
		log(LogError, "Docker API open on the network")
		emit(Finding{
			ID: fmt.Sprintf("docker-api-%d", h), Severity: sev, CWE: "CWE-284", Certain: h == 2375,
			Title: "Docker can be controlled from outside", Affected: []string{fmt.Sprintf("port %d", h)}, Detail: detail,
			Recommendation: "Remove the tcp:// address from Docker's settings. To manage Docker from your computer, go through SSH.",
			Fix:            &Fix{Where: "On your computer instead", Shell: true, Code: "docker -H ssh://user@your-server ps"},
			References:     []string{"https://docs.docker.com/engine/security/protect-access/"},
		})
	}
	return all
}

// sensitivePorts are services that have no business on the open internet.
var sensitivePorts = map[int]string{
	21: "FTP", 23: "Telnet", 111: "RPC", 135: "RPC", 139: "File sharing", 445: "File sharing", 512: "Remote shell", 513: "Remote shell",
	873: "rsync", 1433: "SQL Server", 1521: "Oracle", 2049: "NFS", 2379: "etcd", 3306: "MySQL", 3389: "Remote Desktop", 4369: "Erlang",
	5432: "PostgreSQL", 5601: "Kibana", 5672: "RabbitMQ", 5900: "VNC", 5984: "CouchDB", 6379: "Redis", 6443: "Kubernetes", 8086: "InfluxDB",
	8123: "ClickHouse", 9042: "Cassandra", 9090: "Prometheus", 9200: "Elasticsearch", 9300: "Elasticsearch", 10250: "Kubernetes",
	11211: "Memcached", 15672: "RabbitMQ", 27017: "MongoDB",
}

// sensitiveUDP are abused to flood others. Any other UDP socket may simply be a
// program waiting for an answer, so it is not reported.
var sensitiveUDP = map[int]string{69: "TFTP", 111: "RPC", 161: "SNMP", 389: "LDAP", 1900: "UPnP", 11211: "Memcached"}

func runPorts(_ context.Context, in *Input, emit emitFunc, _ logFunc) int {
	all, open := openPorts(in)
	covered := map[int]bool{0: true, 22: true, 80: true, 443: true, 2375: true, 2376: true}
	for _, db := range in.resourcesOfType("database") {
		if attrString(db.Attributes, "exposure") == "public" && len(db.Ports) > 0 {
			covered[db.Ports[0].Host] = true // reported by the databases check
		}
	}
	var risky, other []string
	var riskyPorts, otherPorts []Resource
	for _, p := range open {
		h, proto := p.Ports[0].Host, p.Ports[0].Protocol
		owner := attrString(p.Attributes, "process")
		// sshd on another port is still just SSH.
		if owner == "sshd" {
			continue
		}
		name, bad := sensitivePorts[h]
		if proto == "udp" {
			if name, bad = sensitiveUDP[h]; !bad {
				continue
			}
		} else if covered[h] {
			continue
		}
		if owner == "docker-proxy" || owner == "" {
			if c := containerOn(in, h); c != "" {
				owner = c
			}
		}
		label := fmt.Sprintf("%d", h)
		if proto == "udp" {
			label += "/udp"
		}
		if owner != "" {
			label += " · " + owner
		} else if name != "" {
			label += " · " + name
		}
		if bad && name != "" {
			risky, riskyPorts = append(risky, label), append(riskyPorts, p)
		} else {
			other, otherPorts = append(other, label), append(otherPorts, p)
		}
	}
	if len(risky) > 0 {
		emit(Finding{
			ID: "ports-sensitive", Severity: SeverityHigh, CWE: "CWE-668", Certain: true,
			Title:          "Internal services are open to the internet",
			Affected:       risky,
			Detail:         "These are made for use inside a network and are scanned for all day. A firewall may still block them; the port itself is open.",
			Recommendation: "Let them listen on this server only.",
			Fix:            portFix(in, riskyPorts),
		})
	}
	if len(other) > 0 {
		emit(Finding{
			ID: "ports-other", Severity: SeverityLow, CWE: "CWE-668", Certain: true,
			Title:          plural(len(other), "more port is", "more ports are") + " open to the internet",
			Affected:       other,
			Detail:         "Fine if you meant to. If a site in front already leads there, visitors can go around it, and around its HTTPS.",
			Recommendation: "Close the ones that only your proxy or this server needs.",
			Fix:            portFix(in, otherPorts),
		})
	}
	return all
}

func containerOn(in *Input, port int) string {
	for _, c := range in.resourcesOfType("docker_container") {
		for _, p := range c.Ports {
			if p.Host == port {
				return c.Name
			}
		}
	}
	return ""
}

// portFix is about Docker when Docker opened the port: ufw rules do not apply
// to published container ports, which surprises nearly everyone.
func portFix(in *Input, ports []Resource) *Fix {
	var compose, ufw []string
	for _, p := range ports {
		h := p.Ports[0].Host
		inner := 0
		for _, c := range in.resourcesOfType("docker_container") {
			for _, cp := range c.Ports {
				if cp.Host == h && inner == 0 {
					inner = cp.Container
				}
			}
		}
		if inner > 0 {
			compose = append(compose, fmt.Sprintf("  - \"127.0.0.1:%d:%d\"", h, inner))
		} else {
			ufw = append(ufw, fmt.Sprintf("sudo ufw deny %d/%s", h, p.Ports[0].Protocol))
		}
	}
	const check = "sudo ss -ltnp | grep -E '0.0.0.0|\\[::\\]'"
	if len(compose) > 0 {
		return &Fix{Where: "docker-compose.yml (ufw does not block Docker's ports)", Code: "ports:\n" + strings.Join(compose, "\n"), Check: check}
	}
	return &Fix{Where: "On the server", Shell: true, Code: strings.Join(ufw, "\n"), Check: "sudo ufw status"}
}

func plural(n int, one, many string) string {
	if n == 1 {
		return "1 " + one
	}
	return fmt.Sprintf("%d %s", n, many)
}

func runPrivileged(_ context.Context, in *Input, emit emitFunc, _ logFunc) int {
	list := in.resourcesOfType("docker_container")
	var priv, ipc []string
	for _, c := range list {
		if attrBool(c.Attributes, "privileged") {
			priv = append(priv, c.Name)
		} else if attrString(c.Attributes, "ipc_mode") == "host" {
			ipc = append(ipc, c.Name)
		}
	}
	if len(priv) > 0 {
		emit(Finding{
			ID: "privileged", Severity: SeverityHigh, CWE: "CWE-250", Certain: true,
			Title: "Containers with full power over the server", Affected: priv,
			Detail:         "Privileged mode takes the walls away: whoever breaks into one of these owns the server.",
			Recommendation: "Give it only what it needs. Its documentation usually names the capability or device.",
			Fix:            &Fix{Where: "docker-compose.yml", Code: "# instead of  privileged: true\ncap_add:\n  - NET_ADMIN", Check: "docker inspect -f '{{.HostConfig.Privileged}}' " + priv[0]},
		})
	}
	if len(ipc) > 0 {
		emit(Finding{
			ID: "ipc-host", Severity: SeverityLow, CWE: "CWE-668", Certain: true,
			Title: "Containers share memory with the server", Affected: ipc,
			Detail:         "They can read and change shared memory of programs outside the container.",
			Recommendation: "If it only needs more shared memory, give it its own.",
			Fix:            &Fix{Where: "docker-compose.yml", Code: "# instead of  ipc: host\nshm_size: 1gb"},
		})
	}
	return len(list)
}

func runDockerSocket(_ context.Context, in *Input, emit emitFunc, _ logFunc) int {
	list := in.resourcesOfType("docker_container")
	var on []string
	open := false
	for _, c := range list {
		// Pulse's own agent reads it to discover containers.
		if img := attrString(c.Attributes, "image"); strings.Contains(img, "pulse") && strings.Contains(img, "agent") {
			continue
		}
		for _, v := range c.Volumes {
			if src, _, _ := strings.Cut(v, ":"); strings.HasSuffix(src, "/docker.sock") {
				on = append(on, c.Name)
				open = open || published(c)
				break
			}
		}
	}
	if len(on) > 0 {
		sev := SeverityLow
		if open {
			sev = SeverityMedium
		}
		emit(Finding{
			ID: "docker-socket", Severity: sev, CWE: "CWE-250", Certain: true,
			Title: "Containers that can control Docker", Affected: on,
			Detail:         "Expected for tools like Portainer or Traefik, but it makes them as powerful as root. Mounting it read-only does not change that.",
			Recommendation: "Remove the mount where it is not needed. Where it is, put a filter in between that only allows reading.",
			Fix: &Fix{Where: "docker-compose.yml", Code: "socket-proxy:\n  image: tecnativa/docker-socket-proxy:<version>\n  environment:\n    CONTAINERS: 1\n  volumes:\n" +
				"    - /var/run/docker.sock:/var/run/docker.sock:ro\n# then point the tool at  tcp://socket-proxy:2375"},
		})
	}
	return len(list)
}

func runMemoryLimits(_ context.Context, in *Input, emit emitFunc, _ logFunc) int {
	var free []string
	seen := 0
	for _, c := range in.resourcesOfType("docker_container") {
		lim, ok := attrFloat(c.Attributes, "memory_limit")
		if c.Status != "running" || !ok {
			continue
		}
		// Docker reports the server's own memory when no limit is set.
		if lim > 0 && in.HostMemory == 0 {
			continue
		}
		seen++
		if lim == 0 || lim >= in.HostMemory*0.98 {
			free = append(free, c.Name)
		}
	}
	if len(free) > 0 {
		emit(Finding{
			ID: "memory-limits", Severity: SeverityInfo, CWE: "CWE-770", Certain: true,
			Title: plural(len(free), "container has", "containers have") + " no memory limit", Affected: free,
			Detail:         "One leak or attack can use up all memory and take everything else down with it.",
			Recommendation: "Start with the ones that face visitors. Set the limit well above what they use now.",
			Fix:            &Fix{Where: "docker-compose.yml", Code: "mem_limit: 512m", Check: "docker stats --no-stream"},
		})
	}
	return seen
}

func runImages(_ context.Context, in *Input, emit emitFunc, _ logFunc) int {
	list := in.resourcesOfType("docker_container")
	var loose []string
	example := ""
	seen := map[string]bool{}
	for _, c := range list {
		img := attrString(c.Attributes, "image")
		if !floating(img) || builtHere(c, img) || seen[img] {
			continue
		}
		seen[img] = true
		loose = append(loose, img)
		if example == "" {
			example = strings.TrimSuffix(img, ":latest")
		}
	}
	if len(loose) > 0 {
		sort.Strings(loose)
		emit(Finding{
			ID: "images", Severity: SeverityInfo, CWE: "CWE-1104", Certain: true,
			Title: plural(len(loose), "image has", "images have") + " no fixed version", Affected: loose,
			Detail:         "The next pull can bring a different version, and you cannot see which one is running now.",
			Recommendation: "Name a version, and raise it when you choose to.",
			Fix:            &Fix{Where: "docker-compose.yml", Code: "image: " + example + ":<version>", Check: "docker image inspect -f '{{.RepoDigests}}' " + example},
		})
	}
	return len(list)
}

// floating reports whether an image reference has no version. A colon before
// the last slash belongs to the registry's port.
func floating(img string) bool {
	if img == "" || strings.Contains(img, "@sha256:") || strings.HasPrefix(img, "sha256:") {
		return false
	}
	last := img[strings.LastIndex(img, "/")+1:]
	_, tag, ok := strings.Cut(last, ":")
	if !ok {
		// A bare id: what Docker shows once the tag moved to a newer image.
		return len(last) != 12 || strings.Trim(last, "0123456789abcdef") != ""
	}
	return tag == "latest"
}

// builtHere recognises images Compose built from the project itself. They have
// no version by nature, and nothing to pull.
func builtHere(c Resource, img string) bool {
	project, service := attrString(c.Attributes, "compose_project"), attrString(c.Attributes, "compose_service")
	img = strings.TrimSuffix(img, ":latest")
	return project != "" && (img == project+"-"+service || img == project+"_"+service) || strings.HasSuffix(img, ":local")
}

func runCertificateFiles(_ context.Context, in *Input, emit emitFunc, _ logFunc) int {
	list := in.resourcesOfType("tls_certificate")
	var over, soon []string
	for _, cert := range list {
		days, ok := attrFloat(cert.Attributes, "days_left")
		// What a site really sends beats what lies on disk.
		if !ok || days >= renewBy || (in.live && servedLive(in, cert)) {
			continue
		}
		if days < 0 {
			over = append(over, cert.Name)
		} else {
			soon = append(soon, fmt.Sprintf("%s · %d days", cert.Name, int(days)))
		}
	}
	if len(over) > 0 {
		emit(Finding{
			ID: "certificate-files-over", Severity: SeverityLow, CWE: "CWE-298",
			Title: "Certificate files that ran out", Affected: over,
			Detail:         "If a site or service still uses one of these, visitors get a warning instead.",
			Recommendation: "Renew the ones in use and delete the rest.",
			Fix:            renewFix,
		})
	}
	if len(soon) > 0 {
		emit(Finding{
			ID: "certificate-files-soon", Severity: SeverityLow, CWE: "CWE-298", Certain: true,
			Title: "Certificate files about to run out", Affected: soon,
			Detail:         "Automatic renewal happens around 30 days before the end, so it seems to have stopped.",
			Recommendation: "Try a renewal and read what it says.",
			Fix:            renewFix,
		})
	}
	return len(list)
}

// renewBy is how many days before the end a certificate is worth a warning.
// Let's Encrypt clients renew at 30, so anything above that is normal.
const renewBy = 14

var renewFix = &Fix{Where: "With certbot, on the server", Shell: true, Code: "sudo certbot renew --dry-run\nsudo certbot renew", Check: "sudo certbot certificates"}

func servedLive(in *Input, cert Resource) bool {
	names := append(attrStrings(cert.Attributes, "dns_names"), cert.Name)
	for _, t := range in.Targets {
		for _, n := range names {
			if n == t.FQDN || (strings.HasPrefix(n, "*.") && strings.HasSuffix(t.FQDN, n[1:])) {
				return true
			}
		}
	}
	return false
}
