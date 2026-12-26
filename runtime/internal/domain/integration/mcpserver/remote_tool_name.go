package mcpserver

import (
	"errors"
	"fmt"
	"regexp"
)

var (
	remoteToolNameExpression = regexp.MustCompile(`^[A-Za-z0-9_.-]{1,128}$`)

	errInvalidRemoteToolName = errors.New("mcpserver: invalid remote tool name")
)

type RemoteToolName struct {
	value string
}

func ParseRemoteToolName(raw string) (RemoteToolName, error) {
	if !remoteToolNameExpression.MatchString(raw) {
		return RemoteToolName{}, fmt.Errorf("%w: %q must match %s", errInvalidRemoteToolName, raw, remoteToolNameExpression)
	}
	return RemoteToolName{value: raw}, nil
}

func (n RemoteToolName) Validate() error {
	if n.value == "" {
		return fmt.Errorf("%w: name is unset", errInvalidRemoteToolName)
	}
	return nil
}

func (n RemoteToolName) String() string { return n.value }
