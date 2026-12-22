package scanner

// Categories is the grouping the security page renders, by what is at stake. Order is
// meaningful — it's the display order.
func Categories() []Category {
	return []Category{
		{ID: "access", Name: "Logins", Description: "SSH, keys and passwords", Icon: "key"},
		{ID: "network", Name: "Open doors", Description: "Ports and databases the internet can reach", Icon: "door"},
		{ID: "containers", Name: "Containers", Description: "What a container could do to the server", Icon: "box"},
		{ID: "encryption", Name: "Encryption", Description: "Certificates and HTTPS", Icon: "lock"},
		{ID: "websites", Name: "Websites", Description: "What your sites give away or let in", Icon: "globe"},
	}
}

// OWASP Top 10 (2021) short references, reused across findings.
const (
	owaspA01 = "A01:2021 Broken Access Control"
	owaspA02 = "A02:2021 Cryptographic Failures"
	owaspA03 = "A03:2021 Injection"
	owaspA04 = "A04:2021 Insecure Design"
	owaspA05 = "A05:2021 Security Misconfiguration"
	owaspA06 = "A06:2021 Vulnerable & Outdated Components"
	owaspA07 = "A07:2021 Identification & Authentication Failures"
	owaspA08 = "A08:2021 Software & Data Integrity Failures"
	owaspA09 = "A09:2021 Security Logging & Monitoring Failures"
	owaspA10 = "A10:2021 Server-Side Request Forgery"
)
