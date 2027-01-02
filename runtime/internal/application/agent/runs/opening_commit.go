package runs

import (
	"errors"
	"fmt"
	"slices"

	"github.com/Tangerg/flame/runtime/internal/application/operation"
	"github.com/Tangerg/flame/runtime/internal/domain/run"
	"github.com/Tangerg/flame/runtime/internal/domain/run/transcript"
	"github.com/Tangerg/flame/runtime/internal/domain/session"
	"github.com/Tangerg/flame/sdk/go/identity"
	"github.com/Tangerg/scope/core/chat"
)

type OpeningCommit struct {
	commitID          CommitID
	action            openingAction
	commandAcceptance *CommandAcceptance
	input             transcript.Item
}

type openingAction interface {
	owner() (identity.SessionID, identity.RunID, identity.SegmentID)
}

type admissionOpening struct {
	draft   run.Draft
	initial *session.Session
	basis   *OpeningBasis
	actor   *operation.Actor
	message *chat.Message
}

type resumeOpening struct {
	draft      run.TreeResumeDraft
	acceptance *ResumeAcceptance
}

func newAdmissionOpeningCommit(spec segmentSpec, value rootOpening) (OpeningCommit, error) {
	admit := value.draft(spec)
	action := admissionOpening{
		draft: admit, initial: value.InitialSession, basis: value.Basis,
		actor: value.Actor, message: value.ConversationInput,
	}
	if err := action.validate(); err != nil {
		return OpeningCommit{}, err
	}
	opening := OpeningCommit{commitID: newRunCommitID(), action: action}
	if !value.ModelOnlyInput && len(value.Input) != 0 {
		item, err := transcript.NewUserMessage(transcript.ItemIdentity{
			SessionID: admit.SessionID, RunID: admit.RunID, ItemID: NewItemID(), OccurredAt: admit.CreatedAt,
		}, transcript.UserInputOpening, value.Input)
		if err != nil {
			return OpeningCommit{}, err
		}
		opening.input = item
	}
	return opening, nil
}

func newResumeOpeningCommit(resume run.TreeResumeDraft, value treeResumption) (OpeningCommit, error) {
	action := resumeOpening{draft: resume, acceptance: value.ResumeAcceptance}
	if err := action.validate(); err != nil {
		return OpeningCommit{}, err
	}
	opening := OpeningCommit{commitID: newRunCommitID(), action: action}
	if input := value.Input; input != nil {
		root := resume.Root()
		item, err := transcript.NewUserMessage(transcript.ItemIdentity{
			SessionID: root.SessionID(), RunID: root.ID(), ItemID: input.itemID, OccurredAt: root.UpdatedAt(),
		}, transcript.UserInputResume, input.content)
		if err != nil {
			return OpeningCommit{}, err
		}
		opening.input = item
	}
	return opening, nil
}

func cloneOpeningAdmission(admit run.Draft) run.Draft {
	admit.Capabilities = admit.Capabilities.Clone()
	return admit
}

func cloneOpeningResume(resume run.TreeResumeDraft) run.TreeResumeDraft {
	resume.Runs = slices.Clone(resume.Runs)
	return resume
}

func (a admissionOpening) validate() error {
	if a.actor != nil {
		if err := a.actor.Validate(); err != nil {
			return err
		}
	}
	if err := a.draft.Validate(); err != nil {
		return fmt.Errorf("runs: opening admission: %w", err)
	}
	if a.draft.Lineage.IsChild() {
		return errors.New("runs: child admission belongs to the execution tree")
	}
	if a.basis != nil && (a.initial != nil || a.basis.SessionID != a.draft.SessionID) {
		return errors.New("runs: start condition addresses a different session")
	}
	if a.initial != nil && (a.initial.ID() != a.draft.SessionID || a.initial.Revision() != 1) {
		return errors.New("runs: opening initial session differs from admitted run")
	}
	return nil
}

func (r resumeOpening) validate() error {
	if err := r.draft.Validate(); err != nil {
		return fmt.Errorf("runs: opening resume: %w", err)
	}
	if r.acceptance == nil || len(r.acceptance.itemChanges) == 0 {
		return errors.New("runs: resume acceptance has no settled items")
	}
	root := r.draft.Root()
	if r.acceptance.SessionID() != root.SessionID() || r.acceptance.expected.Root().RunID != root.ID() {
		return errors.New("runs: opening resume acceptance differs from the resumed tree")
	}
	return nil
}

func (o OpeningCommit) CommitID() CommitID { return o.commitID }

func (o OpeningCommit) Admission() (run.Draft, bool) {
	admission, ok := o.action.(admissionOpening)
	if !ok {
		return run.Draft{}, false
	}
	return cloneOpeningAdmission(admission.draft), true
}

func (o OpeningCommit) Resume() (run.TreeResumeDraft, ResumeAcceptance, bool) {
	resume, ok := o.action.(resumeOpening)
	if !ok {
		return run.TreeResumeDraft{}, ResumeAcceptance{}, false
	}
	return cloneOpeningResume(resume.draft), *resume.acceptance, true
}

func (o OpeningCommit) InitialSession() (session.Session, bool) {
	admission, _ := o.action.(admissionOpening)
	if admission.initial == nil {
		return session.Session{}, false
	}
	return *admission.initial, true
}

func (o OpeningCommit) Basis() *OpeningBasis {
	admission, _ := o.action.(admissionOpening)
	if admission.basis == nil {
		return nil
	}
	return new(*admission.basis)
}

func (o OpeningCommit) Actor() (operation.Actor, bool) {
	admission, ok := o.action.(admissionOpening)
	if !ok || admission.actor == nil {
		return operation.Actor{}, false
	}
	return *admission.actor, true
}

func (o OpeningCommit) CommandAcceptance() (CommandAcceptance, bool) {
	if o.commandAcceptance == nil {
		return CommandAcceptance{}, false
	}
	return *o.commandAcceptance, true
}

func (o OpeningCommit) OwnerIdentity() (sessionID identity.SessionID, runID identity.RunID, segmentID identity.SegmentID, err error) {
	if o.action == nil {
		return identity.SessionID{}, identity.RunID{}, identity.SegmentID{}, errors.New("runs: opening has no owner")
	}
	sessionID, runID, segmentID = o.action.owner()
	return sessionID, runID, segmentID, nil
}

func (a admissionOpening) owner() (identity.SessionID, identity.RunID, identity.SegmentID) {
	return a.draft.SessionID, a.draft.RunID, a.draft.SegmentID
}

func (r resumeOpening) owner() (identity.SessionID, identity.RunID, identity.SegmentID) {
	root := r.draft.Root()
	return root.SessionID(), root.ID(), root.ActiveSegmentID()
}

func (o OpeningCommit) UserInput() (transcript.Item, bool) {
	return o.input, !o.input.ID().IsZero()
}

// ConversationInput borrows the composed message for this write. A resumed
// input enters the conversation only when the model receives it.
func (o OpeningCommit) ConversationInput() (chat.Message, bool) {
	admission, ok := o.action.(admissionOpening)
	if !ok || admission.message == nil {
		return chat.Message{}, false
	}
	return *admission.message, true
}
