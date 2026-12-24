package resource

import "strings"

// DisplayStatus returns the status already reported by the API, or "-" when the
// resource does not expose a status. A service's not_suspended status indicates
// its suspension state, not the health or result of its latest deploy.
func DisplayStatus(r Resource) string {
	if s, ok := r.(interface{ ResourceStatus() string }); ok {
		if status := s.ResourceStatus(); status != "" {
			return strings.ReplaceAll(status, "_", " ")
		}
	}
	return "-"
}
