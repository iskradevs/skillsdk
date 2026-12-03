package manifest

import (
	"net/url"
	"strings"
)

// MCPResourceCoversEndpoint checks the HTTPS authority and path binding of an
// OAuth resource. Exact escaped paths are opaque identities. A parent resource
// may cover a child path only when both paths have unambiguous segments.
func MCPResourceCoversEndpoint(resource, endpoint string) bool {
	r, err := NormalizeMCPEndpoint(resource)
	if err != nil {
		return false
	}
	e, err := NormalizeMCPEndpoint(endpoint)
	if err != nil {
		return false
	}
	if r == e {
		return true
	}
	resourceURL, _ := url.Parse(r)
	endpointURL, _ := url.Parse(e)
	if resourceURL.Host != endpointURL.Host {
		return false
	}
	resourcePath, endpointPath := resourceURL.EscapedPath(), endpointURL.EscapedPath()
	if !mcpPathHasUnambiguousSegments(resourcePath) || !mcpPathHasUnambiguousSegments(endpointPath) {
		return false
	}
	return strings.HasPrefix(endpointPath, strings.TrimSuffix(resourcePath, "/")+"/")
}

func mcpPathHasUnambiguousSegments(escaped string) bool {
	lower := strings.ToLower(escaped)
	if strings.Contains(lower, "%2f") || strings.Contains(lower, "%5c") {
		return false
	}
	decoded, err := url.PathUnescape(escaped)
	if err != nil || strings.Contains(decoded, `\`) {
		return false
	}
	for _, segment := range strings.Split(decoded, "/") {
		if segment == "." || segment == ".." {
			return false
		}
	}
	return true
}
