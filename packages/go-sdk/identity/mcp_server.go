package identity

import (
	"fmt"
	"regexp"
)

const MaximumMCPServerNameCharacters = 32

var mcpServerName = regexp.MustCompile(fmt.Sprintf(`^[a-z0-9][a-z0-9._-]{0,%d}$`, MaximumMCPServerNameCharacters-1))

func MCPServerNamePattern() string        { return mcpServerName.String() }
func ValidMCPServerName(name string) bool { return mcpServerName.MatchString(name) }
