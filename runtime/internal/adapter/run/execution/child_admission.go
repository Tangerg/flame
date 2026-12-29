package execution

import (
	"context"
	"errors"
	"fmt"
	"slices"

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
	if !deployments.managedChild(admission.ProgramRef()) {
		return errors.New("execution: unmanaged child process is outside the Runtime projection contract")
	}
	if deployments.interactionChild(admission.ProgramRef()) {
		return nil
	}
	return i.admitDelegateChild(ctx, admission)
}

func (i *interactionSession) admitDelegateChild(ctx context.Context, admission scoperun.ProcessAdmission) error {
	relation := admission.ProcessID()
	parentID, _ := relation.Parent()
	childKey, _ := relation.Key()
	managed := i.delegateCall(parentID, childKey)
	if managed == nil {
		return errors.New("execution: child admission has no durably observed delegate call")
	}
	managed.mu.Lock()
	defer managed.mu.Unlock()
	if managed.target != admission.ProgramRef() {
		return errors.New("execution: child admission differs from its delegate binding")
	}
	if managed.admission.Valid() {
		if !sameManagedAdmission(managed.admission, admission) {
			return errors.New("execution: repeated child admission changed immutable identity")
		}
		return nil
	}
	parent, found := i.memberOwner(parentID)
	if !found {
		return errors.New("execution: delegate admission has no owning member")
	}
	call, err := i.commitToolStart(ctx, parent.String(), managed.toolStart())
	if err != nil {
		return fmt.Errorf("execution: commit delegate call start: %w", err)
	}
	managed.admission = admission
	managed.binding = call.Child(relation.String())
	return nil
}

func sameManagedAdmission(left, right scoperun.ProcessAdmission) bool {
	return left.Valid() && right.Valid() && left.ProcessID() == right.ProcessID() &&
		left.ProgramRef() == right.ProgramRef() &&
		left.Descriptor().Digest() == right.Descriptor().Digest() &&
		left.Budget() == right.Budget() &&
		slices.Equal(left.Capabilities().Values(), right.Capabilities().Values())
}
