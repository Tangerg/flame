package run

import (
	"errors"
	"fmt"
	"strings"
)

type LossReason string

const (
	LossRestart                 LossReason = "restart"
	LossIsolatedWorkspace       LossReason = "isolatedWorkspace"
	LossWorkspaceUnavailable    LossReason = "workspaceUnavailable"
	LossOtherBuild              LossReason = "otherBuild"
	LossWaitingStateUnavailable LossReason = "waitingStateUnavailable"
	LossConfigurationChanged    LossReason = "configurationChanged"
	LossUnresolvedEffects       LossReason = "unresolvedEffects"
	LossUnresolvedModelCall     LossReason = "unresolvedModelCall"
)

func (l LossReason) Valid() bool {
	switch l {
	case LossRestart, LossIsolatedWorkspace, LossWorkspaceUnavailable, LossOtherBuild,
		LossWaitingStateUnavailable, LossConfigurationChanged, LossUnresolvedEffects, LossUnresolvedModelCall:
		return true
	default:
		return false
	}
}

type Loss struct {
	Reason LossReason
	Detail string
}

func (l Loss) Validate() error {
	if !l.Reason.Valid() {
		return fmt.Errorf("run: unknown loss reason %q", l.Reason)
	}
	if l.Detail != strings.TrimSpace(l.Detail) {
		return errors.New("run: loss detail has surrounding whitespace")
	}
	return nil
}
