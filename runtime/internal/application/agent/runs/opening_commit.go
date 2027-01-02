package runs

import (
	"errors"
	"fmt"

	"github.com/Tangerg/flame/runtime/internal/application/operation"
	"github.com/Tangerg/flame/runtime/internal/domain/run"
	"github.com/Tangerg/flame/runtime/internal/domain/run/transcript"
	"github.com/Tangerg/flame/runtime/internal/domain/session"
	"github.com/Tangerg/scope/core/chat"
)

type OpeningCommit struct {
	commitID          CommitID
	action            openingAction
	commandAcceptance *CommandAcceptance
	input             transcript.Item
}

type openingAction interface {
	root() run.Run
}

// AdmissionCommit borrows the opening data for the transaction. A resumed
// input enters the conversation only when the model receives it.
type AdmissionCommit struct {
	Admission      run.Admission
	InitialSession *session.Session
	Basis          *OpeningBasis
	Actor          *operation.Actor
	Message        *chat.Message
}

type resumeOpening struct {
	tree    run.TreeResume
	answers ResumeAcceptance
}

func newAdmissionOpeningCommit(spec segmentSpec, value rootOpening) (OpeningCommit, error) {
	if value.ModelOnlyInput && value.GoalIncarnationID.IsZero() {
		return OpeningCommit{}, errors.New("runs: model-only opening input requires a goal root")
	}
	if message := value.ConversationInput; len(value.Input) > 0 || message != nil {
		if message == nil || message.Role != chat.RoleUser || message.Validate() != nil {
			return OpeningCommit{}, errors.New("runs: fresh root requires its exact composed conversation input")
		}
	}
	if value.Actor != nil {
		if err := value.Actor.Validate(); err != nil {
			return OpeningCommit{}, err
		}
	}
	if value.Basis != nil && (value.InitialSession != nil || value.Basis.SessionID != spec.SessionID) {
		return OpeningCommit{}, errors.New("runs: start condition addresses a different session")
	}
	if initial := value.InitialSession; initial != nil && (initial.ID() != spec.SessionID || initial.Revision() != 1) {
		return OpeningCommit{}, errors.New("runs: opening initial session differs from admitted run")
	}
	admission, err := run.Admit(value.draft(spec))
	if err != nil {
		return OpeningCommit{}, fmt.Errorf("runs: admit root: %w", err)
	}
	action := AdmissionCommit{
		Admission: admission, InitialSession: value.InitialSession, Basis: value.Basis,
		Actor: value.Actor, Message: value.ConversationInput,
	}
	opening := OpeningCommit{commitID: newRunCommitID(), action: action}
	if !value.ModelOnlyInput && len(value.Input) != 0 {
		root := admission.State()
		item, err := transcript.NewUserMessage(transcript.ItemIdentity{
			SessionID: root.SessionID(), RunID: root.ID(), ItemID: NewItemID(), OccurredAt: root.CreatedAt(),
		}, transcript.UserInputOpening, value.Input)
		if err != nil {
			return OpeningCommit{}, err
		}
		opening.input = item
	}
	return opening, nil
}

func newResumeOpeningCommit(resume run.TreeResume, value treeResumption) (OpeningCommit, error) {
	answers := value.ResumeAcceptance
	if answers == nil || len(answers.itemChanges) == 0 {
		return OpeningCommit{}, errors.New("runs: resume acceptance has no settled items")
	}
	if err := resume.CheckRoot(answers.SessionID(), answers.expected.Root().RunID); err != nil {
		return OpeningCommit{}, err
	}
	opening := OpeningCommit{
		commitID: newRunCommitID(),
		action:   resumeOpening{tree: resume, answers: *answers},
	}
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

func (o OpeningCommit) CommitID() CommitID { return o.commitID }

func (o OpeningCommit) Root() run.Run { return o.action.root() }

func (a AdmissionCommit) root() run.Run { return a.Admission.State() }

func (r resumeOpening) root() run.Run { return r.tree.Root() }

func (o OpeningCommit) Admission() (AdmissionCommit, bool) {
	admission, ok := o.action.(AdmissionCommit)
	return admission, ok
}

type ResumeCommit struct {
	Tree         run.TreeResume
	Answers      ResumeAcceptance
	Continuation AcceptedContinuation
}

func (o OpeningCommit) Resume() (ResumeCommit, bool) {
	action, ok := o.action.(resumeOpening)
	if !ok {
		return ResumeCommit{}, false
	}
	return ResumeCommit{
		Tree: action.tree, Answers: action.answers,
		Continuation: AcceptedContinuation{
			SessionID: action.answers.SessionID(), Pending: action.answers.Pending(),
			InputItemID: o.input.ID(), Segments: acceptedSegments(action.tree),
		},
	}, true
}

func (o OpeningCommit) CommandAcceptance() (CommandAcceptance, bool) {
	if o.commandAcceptance == nil {
		return CommandAcceptance{}, false
	}
	return *o.commandAcceptance, true
}

func (o OpeningCommit) UserInput() (transcript.Item, bool) {
	return o.input, !o.input.ID().IsZero()
}
