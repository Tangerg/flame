package execution

import (
	"context"
	"errors"
	"fmt"

	scoperun "github.com/Tangerg/scope/agent/run"
)

func (i *interactionSession) admitProcess(
	ctx context.Context,
	admission scoperun.ProcessAdmission,
) error {
	if !admission.Valid() {
		return errors.New("execution: interaction received an invalid process admission")
	}
	relation := admission.ProcessID()
	deployments, err := i.state.boundDeployments()
	if err != nil {
		return err
	}
	if relation.Depth() == 0 {
		if admission.ProgramRef() != deployments.root.Ref() {
			return errors.New("execution: interaction root admission changed deployment")
		}
		if relation != i.rootID {
			return errors.New("execution: interaction root differs from the run's start identity")
		}
		return nil
	}
	if deployments.interactionChild(admission.ProgramRef()) {
		return nil
	}
	return i.admitDelegateChild(ctx, admission)
}

func (i *interactionSession) admitDelegateChild(ctx context.Context, admission scoperun.ProcessAdmission) error {
	child := admission.ProcessID()
	parent, _ := child.Parent()
	owner := interactionMember(parent)
	i.state.mu.Lock()
	call := i.state.bindings.calls[child]
	runID := i.state.bindings.members[owner]
	i.state.mu.Unlock()
	if call == nil || call.launch == nil || call.launch.program != admission.ProgramRef() {
		return errors.New("execution: child admission differs from its delegate binding")
	}
	if runID.IsZero() {
		return errors.New("execution: delegate admission has no owning member")
	}
	admitted, err := i.commitToolStart(ctx, owner.String(), call.start)
	if err != nil {
		return fmt.Errorf("execution: commit delegate call start: %w", err)
	}
	i.state.mu.Lock()
	call.launch.binding = admitted.Child(child.String())
	i.state.mu.Unlock()
	return nil
}
