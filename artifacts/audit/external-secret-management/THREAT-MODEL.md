# Threat model

User-supplied provider URLs are an SSRF surface. HTTPS is default. HTTP, private networks, and loopback require platform policy. Userinfo, non-HTTP schemes, metadata endpoints, cross-origin redirects, and credential forwarding are denied. DNS is checked before connect and the connected address is checked again.

Organization administrators cannot weaken the platform network policy. A platform administrator does not automatically read another project's secret values.

An author of a trusted pipeline can exfiltrate secrets that pipeline is allowed to receive. Log masking is not a control against that. Untrusted pull requests stay subject to protected-run decisions.

External values are not written to PostgreSQL, audit, metrics labels, API responses, or frontend state. Access tokens stay in process memory.
