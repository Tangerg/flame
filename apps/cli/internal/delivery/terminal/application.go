package terminal

import (
	"context"
	"errors"
	"fmt"
	"image"
	"time"

	"github.com/Tangerg/flame/apps/cli/internal/adapter/filesystem/attachment"
	runworkflow "github.com/Tangerg/flame/apps/cli/internal/application/agent/run"
	"github.com/Tangerg/flame/apps/cli/internal/application/extensions"
	"github.com/Tangerg/flame/apps/cli/internal/application/mutation"
	"github.com/Tangerg/flame/apps/cli/internal/application/pluginview"
	"github.com/Tangerg/flame/apps/cli/internal/application/settings"
	"github.com/Tangerg/flame/apps/cli/internal/application/workbench"
	"github.com/Tangerg/flame/apps/cli/internal/domain/authoring"
	"github.com/Tangerg/flame/apps/cli/internal/domain/conversation"
	"github.com/Tangerg/oolong/extensions/highlight"
	"github.com/Tangerg/oolong/ui/base"
	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/keymap"
	"github.com/Tangerg/oolong/ui/core/program"
	"github.com/Tangerg/oolong/ui/core/scene"
	"github.com/Tangerg/oolong/ui/core/term"
	"github.com/Tangerg/oolong/ui/kit"
)

const composerMaxRows = 6

const (
	sendPrompt                      = keymap.Action(settings.ActionSend)
	toggleMultiline                 = keymap.Action(settings.ActionMultiline)
	steerPrompt                     = keymap.Action(settings.ActionSteer)
	jumpTurn                        = keymap.Action(settings.ActionJump)
	toggleSidebar                   = keymap.Action(settings.ActionSidebar)
	showPlan                        = keymap.Action(settings.ActionPlan)
	showLiveOutput                  = keymap.Action(settings.ActionLiveOutput)
	insertNewline                   = keymap.Action(settings.ActionNewline)
	cancelRun                       = keymap.Action(settings.ActionCancelRun)
	quitApp                         = keymap.Action(settings.ActionQuit)
	commandPalette                  = keymap.Action(settings.ActionCommandPalette)
	showShortcuts                   = keymap.Action(settings.ActionShortcuts)
	showSessions                    = keymap.Action(settings.ActionSessions)
	showDashboard                   = keymap.Action(settings.ActionDashboard)
	showTimeline                    = keymap.Action(settings.ActionTimeline)
	searchTranscript                = keymap.Action(settings.ActionSearch)
	manageQueue                     = keymap.Action(settings.ActionManageQueue)
	chooseModel                     = keymap.Action(settings.ActionChooseModel)
	approvalMode                    = keymap.Action(settings.ActionApprovalMode)
	toggleDetails                   = keymap.Action(settings.ActionToggleDetails)
	openReader        keymap.Action = "open-reader"
	historyPrevious                 = keymap.Action(settings.ActionHistoryPrevious)
	historyNext                     = keymap.Action(settings.ActionHistoryNext)
	promptHistory                   = keymap.Action(settings.ActionPromptHistory)
	attachFile                      = keymap.Action(settings.ActionAttachFile)
	manageAttachments               = keymap.Action(settings.ActionAttachments)
	stashPrompt                     = keymap.Action(settings.ActionStashPrompt)
	newSession                      = keymap.Action(settings.ActionNewSession)
	nextMatch                       = keymap.Action(settings.ActionNextMatch)
	previousMatch                   = keymap.Action(settings.ActionPreviousMatch)
	scrollPageUp                    = keymap.Action(settings.ActionScrollPageUp)
	scrollPageDown                  = keymap.Action(settings.ActionScrollPageDown)
	scrollTop                       = keymap.Action(settings.ActionScrollTop)
	scrollBottom                    = keymap.Action(settings.ActionScrollBottom)
	editPrompt                      = keymap.Action(settings.ActionExternalEditor)
	voiceInput                      = keymap.Action(settings.ActionVoice)
)

type app struct {
	ctx        context.Context
	loop       *program.Runtime
	scope      *program.Scope
	runtimeErr error
	runtime    Runtime

	operations       *operationOwner
	tasks            taskRunner
	runs             *runs
	steering         *steerDesk
	contextEditors   *contextEditing
	reader           *readerSurface
	reviewReader     *readerSurface
	prompts          *interruptPrompts
	confirm          *confirmPrompt
	sessions         *sessionBrowser
	voice            *voiceCapture
	lifecycle        *sessionLifecycle
	screens          screens
	timeline         *timelineDialog
	rollbacks        *pickerDialog[timelineEntry]
	turnPicker       *pickerDialog[turnChoice]
	shellPicker      *shellCatalog
	palette          *pickerDialog[base.Candidate]
	stashes          *pickerDialog[workbench.Stash]
	inputDialog      *base.Dialog
	search           *liveSearch
	queueEditor      *queueEditor
	extensions       *localExtensions
	workspaceChoices *pickerDialog[workspaceChoice]

	transcript *transcriptView
	header     *sessionHeader
	activity   *activityView
	queueView  *queueView
	status     *statusView
	settings   settings.Config

	options        authoring.RunOptions
	runtimeModel   conversation.ModelRef
	composer       *promptComposer
	prompt         *promptView
	commands       commandCatalog
	completion     *promptCompletion
	shell          *shellView
	stack          workspaceScene
	queue          *workbench.Queue
	workbench      *workbench.Store
	localDirectory string

	workbenchHealth workbenchHealth
	confirmation    pressConfirmation
	keys            keyRouter
	attention       attentionCenter

	closed     bool
	closeErr   error
	appearance terminalAppearance
	media      transcriptMedia
}

type appConfig struct {
	context       context.Context
	runtime       Runtime
	pluginViews   pluginview.ViewCatalog
	replayPolicy  mutation.ReplayPolicy
	clientVersion string
	snapshot      conversation.SessionSnapshot

	pluginHost     *extensions.Host
	pluginIssues   []error
	attachments    *attachment.Resolver
	initialDraft   workbench.Draft
	recoveredSteer runworkflow.SteerResult
	settings       settings.Config

	options        authoring.RunOptions
	keyBindings    keyBindings
	queue          *workbench.Queue
	workbench      *workbench.Store
	editor         *draftEditor
	localDirectory string
}

type terminalAppearance struct {
	theme  kit.Theme
	glyphs kit.Glyphs
	syntax highlight.Renderer
}

func newTerminalAppearance(loop *program.Runtime) (terminalAppearance, error) {
	ground := loop.Environment().Ground()
	scheme := highlight.Scheme("github-dark")
	if ground.Light() {
		scheme = "github"
	}
	syntax, err := highlight.New(scheme)
	if err != nil {
		return terminalAppearance{}, fmt.Errorf("terminal appearance: %w", err)
	}
	theme := kit.Suited(ground)
	if loop.Environment().Color() == grid.NoColor {
		theme.Selection = grid.Style{Attr: grid.Reverse}
	}
	theme.Accent.FG = flameOrange
	if ground.Light() {
		theme.Accent.FG = grid.RGBColor(175, 62, 12)
	}
	foreground := theme.Text.FG
	if !ground.FG.Default() {
		foreground = ground.FG
	}
	theme.Subtle.FG = theme.Subtle.FG.Blend(foreground, 0.25)
	theme.Muted.FG = theme.Muted.FG.Blend(foreground, 0.35)
	theme.Context.FG = theme.Muted.FG
	// Text is written on the terminal's own background. A raised surface would
	// show only between the words of a dialog, so clear what it covers instead.
	theme.Surface = grid.Style{FG: theme.Muted.FG}
	return terminalAppearance{
		theme: theme, glyphs: kit.GlyphsFor(loop.Environment().Locale()), syntax: syntax,
	}, nil
}

func newApp(loop *program.Runtime, cfg appConfig) (*app, error) {
	appearance, err := newTerminalAppearance(loop)
	if err != nil {
		return nil, err
	}
	scope, err := loop.NewScope(program.ScopeConfig{Context: cfg.context})
	if err != nil {
		return nil, fmt.Errorf("terminal lifetime: %w", err)
	}
	a := &app{
		ctx: cfg.context, loop: loop, scope: scope, runtime: cfg.runtime,

		operations:     newOperationOwner(scope.Context()),
		header:         newSessionHeader(appearance.theme, appearance.glyphs, cfg.snapshot.Session),
		activity:       newActivityView(appearance.theme, appearance.glyphs),
		queueView:      newQueueView(appearance.theme, appearance.glyphs),
		status:         newStatusView(appearance.theme, appearance.glyphs),
		queue:          cfg.queue,
		workbench:      cfg.workbench,
		localDirectory: cfg.localDirectory,
		settings:       cfg.settings.Clone(),
		options:        cfg.options,
		appearance:     appearance,
		attention:      newAttentionCenter(),
		keys:           keyRouter{keyBindings: cfg.keyBindings},
	}
	a.operations.onFailure = loop.Quit
	cfg.keyBindings.setResolver(func(delay time.Duration, resolve func()) func() {
		return a.after(delay, func() {
			resolve()
			a.prompt.Element().Invalidate()
		})
	})
	a.lifecycle = &sessionLifecycle{state: sessionState{current: cfg.snapshot.Session, context: newSessionContextLease()}}
	a.runs = &runs{
		execution: executionState{conversation: conversation.New()},
		runtime:   cfg.runtime, workbench: cfg.workbench, queue: cfg.queue, replayPolicy: cfg.replayPolicy,
		session: &a.lifecycle.state, every: a.every, setProgress: a.setProgress,
		report: a.reportWorkbenchIssue, link: a, transcript: func() *transcriptView { return a.transcript },
		status: a.status, activity: a.activity,
	}
	a.tasks = taskRunner{loop: loop, operations: a.operations, dispatch: loop.Dispatcher(), scene: loop.Scene(), settled: func() { a.runs.drainQueue() }}
	a.runs.tasks = a.tasks
	a.composer = &promptComposer{
		composerContent: composerContent{ctx: cfg.context, attachments: cfg.attachments, validate: a.validateMessageCapabilities},
		workbench:       cfg.workbench, session: &a.lifecycle.state,
		editor: cfg.editor, terminal: loop.Session(), localDirectory: cfg.localDirectory,
		busy:  a.runs.blocksAdmission,
		after: a.after, closed: func() bool { return a.closed },
		notify: a.message, flash: a.flashPrompt, report: a.reportWorkbenchIssue,
		cleared: a.confirmation.Reset,
	}
	a.composer.drafts.writer = newDraftPersistence(cfg.workbench.SaveDraft, func(result draftPersistenceResult) {
		if err := loop.Dispatcher().Post(func() {
			if a.closed || !a.composer.drafts.writer.Current(result.revision) {
				return
			}
			a.reportWorkbenchIssue(workbenchDraft, result.err)
		}); err != nil {
			a.operations.failDelivery(err)
		}
	})
	diagramTheme := "flexoki-dark"
	if loop.Environment().Ground().Light() {
		diagramTheme = "flexoki"
	}
	a.media = transcriptMedia{runtime: loop, diagramTheme: diagramTheme}
	a.transcript = newTranscriptView(appearance, cfg.settings.UI.TranscriptRetain, cfg.settings.UI.ToolDetails, &a.media)
	a.extensions = &localExtensions{
		host: cfg.pluginHost, issues: cfg.pluginIssues, tasks: a.tasks,
		session: &a.lifecycle.state, localDirectory: cfg.localDirectory, status: a.status,
		notify: a.message, commandsChanged: a.registerCommands,
	}
	a.composer.Editor = a.newPromptEditor()
	installDraft(a.composer.Controller(), cfg.initialDraft)
	a.configureCompletion(appearance)
	a.buildInterface(appearance, cfg.clientVersion)
	a.prompt.bindEditor()
	a.runs.prompts, a.runs.queueEditor, a.runs.composer = a.prompts, a.queueEditor, a.composer
	a.buildSessionPicker(appearance.theme, appearance.glyphs, cfg.replayPolicy)
	a.steering = &steerDesk{
		runtime: a.runtime, workbench: a.workbench, replayPolicy: cfg.replayPolicy,
		composer: a.composer, session: &a.lifecycle.state, runs: a.runs, tasks: a.tasks,
		notify: a.message, report: a.reportWorkbenchIssue, drainQueue: a.runs.drainQueue,
	}
	a.runs.steering = a.steering
	*a.lifecycle = sessionLifecycle{
		state: a.lifecycle.state, root: a, runtime: a.runtime,
		workbench: a.workbench, queue: a.queue, replayPolicy: cfg.replayPolicy, localDirectory: a.localDirectory, tasks: a.tasks,
		report: a.reportWorkbenchIssue, status: a.status, prompt: a.prompt, header: a.header, activity: a.activity,
		runs: a.runs, composer: a.composer, prompts: a.prompts, steering: a.steering, reader: a.reader, confirm: a.confirm,
		sessions: a.sessions, workspaceChoices: a.workspaceChoices,
	}
	a.runs.sessions = a.lifecycle
	a.buildScreens(cfg)
	a.registerCommands()
	if result := cfg.recoveredSteer; result.Outcome() == mutation.Confirmed {
		a.steering.receipts.confirm(result)
	}
	a.lifecycle.restore(cfg.snapshot)
	a.runs.restoreSessionOutbox()
	_ = a.composer.persistDraft()
	a.followRuntimeChanges()
	return a, errors.Join(a.runtimeErr, loop.SetFramePreparation(a.prepareFrame))
}

func (a *app) prepareFrame(width, height int) (bool, error) {
	a.shell.reflowDraft(width, height)
	a.shell.cover(a.prompts.fitDecision(width, height))
	if review := a.sessions.review; review != nil {
		review.fitDecision(width, height)
	}
	return true, nil
}

func (a *app) stopWithError(err error) {
	a.runtimeErr = errors.Join(a.runtimeErr, err)
	a.loop.Quit()
}

func (a *app) after(delay time.Duration, apply func()) func() {
	timer, err := a.scope.After(delay, apply)
	if err != nil {
		if !deliveryStopped(err) {
			a.stopWithError(fmt.Errorf("terminal delayed action: %w", err))
		}
		return nil
	}
	return timer.Stop
}

func (a *app) every(interval time.Duration, apply func()) func() {
	timer, err := a.scope.Every(interval, apply)
	if err != nil {
		if !deliveryStopped(err) {
			a.stopWithError(fmt.Errorf("terminal animation: %w", err))
		}
		return nil
	}
	return timer.Stop
}

func (a *app) setProgress(progress term.Progress) {
	if err := a.loop.Session().SetProgress(progress); err != nil && !errors.Is(err, errors.ErrUnsupported) {
		a.stopWithError(fmt.Errorf("terminal progress: %w", err))
	}
}

func (a *app) newPromptEditor() *kit.Editor {
	appearance := a.appearance
	editor := kit.NewEditor(kit.EditorConfig{
		Behavior: base.EditorConfig{
			Session: newDraftSession(a.message), MaxRows: composerMaxRows,
			Placeholder: "Ask flame anything, / for commands, @ for files",
			Gutter:      promptLineNumbers{kit.LineNumbers{Style: appearance.theme.Muted, Separator: appearance.glyphs.Vertical.String()}},
			Keys:        a.keys.editor,
			Clipboard:   a.loop.Clipboard(),
		},
		Scope:  appearance.theme.Scope(),
		Glyphs: appearance.glyphs,
		Prompt: appearance.glyphs.Marker + " ",
	})
	editor.Controller().Element().SetPaint(func(frame scene.Frame) {
		a.prompt.drawEditor(frame, a.shell.bounds(image.Pt(a.loop.Size())).Size())
	})
	return editor
}

func (a *app) configureCompletion(appearance terminalAppearance) {
	a.completion = newPromptCompletion(promptCompletionConfig{
		editor: &a.composer.composerContent, keys: a.keys.application, files: a.composer.localFileCompletion,
		tasks: a.tasks, commands: &a.commands, theme: appearance.theme, glyphs: appearance.glyphs,
		notify:       a.message,
		availability: func(name string) extensions.CommandAvailability { return a.commands.availability(name, a) },
	})
}

func (a *app) interruptForms(run interruptRun, theme kit.Theme, glyphs kit.Glyphs, history func() *transcriptHistory, leave func()) *interruptPrompts {
	return newInterruptPrompts(interruptPromptsConfig{
		run: run, runs: history, preview: a.previewApproval, editContext: a.contextEditors.open, remember: func() settings.RememberPreference { return a.settings.Approval.Remember },
		stack: &a.stack, theme: theme, glyphs: glyphs, syntax: a.appearance.syntax,
		clipboard: a.loop.Clipboard(), shell: a.shell, reader: a.reviewReader, leaveReview: leave,
	})
}

func (a *app) buildInterface(appearance terminalAppearance, version string) {
	theme, glyphs := appearance.theme, appearance.glyphs
	a.prompt = newPromptView(theme, glyphs, &a.keys, a.composer, a.displayOptions())
	a.prompt.mouse = a.settings.UI.Mouse
	a.prompt.actions = a.runs.promptActions
	a.prompt.newEditor = a.newPromptEditor
	a.completion.prompt = a.prompt
	a.prompt.completion = a.completion
	a.prompt.read = a.handleTranscriptAction
	a.prompt.activate = func(action keymap.Action) {
		if a.prompts.parked() {
			a.handleConfiguredAction(action)
		} else if action == scrollBottom || action == approvalMode || a.focusPrompt() {
			a.handleSessionAction(action)
		}
	}
	a.prompt.queue = a.queueView
	a.prompt.queueHidden = func() bool {
		width, height := a.loop.Size()
		return width < queueMinWidth || densityForShell(width, height).hidesOptionalPanes()
	}
	a.stack.preview = func(event scene.Event) scene.EventResult { return scene.EventResult{Consumed: a.Handle(event.Input())} }
	a.shell = a.newShellView(version)
	a.wireTranscript(a.transcript)
	a.stack.SetContent(a.shell.Element())

	a.queueEditor = newQueueEditor(queueEditorConfig{
		queue: a.queue, session: &a.lifecycle.state, run: a.runs, view: a.queueView,
		stack: &a.stack, theme: theme, glyphs: glyphs, keys: a.keys.queue, clip: a.loop.Clipboard(),
	})
	a.contextEditors = &contextEditing{stack: &a.stack, theme: theme, glyphs: glyphs, clipboard: a.loop.Clipboard(), notify: a.message}
	readerConfig := readerSurfaceConfig{catalog: a.runtime,
		theme: theme, glyphs: glyphs, syntax: a.appearance.syntax, look: a.transcript.look, stack: &a.stack, loop: a.loop,
		tasks: a.tasks, status: a.status, message: func(label string) { a.sessions.catalogNotice(label) },
		followShell: a.followShell, confirmShell: a.confirmShell,
	}
	a.reader = newReaderSurface(readerConfig)
	a.reviewReader = newReaderSurface(readerConfig)
	a.activity.reader = a.reader
	a.prompts = a.interruptForms(a.runs, theme, glyphs, func() *transcriptHistory { return &a.transcript.history }, nil)
	a.prompt.interrupts = a.prompts
	a.buildWorkspacePicker(theme, glyphs)
	a.buildTimeline(theme, glyphs)
	a.rollbacks = a.newRollbackPicker()
	a.turnPicker = a.newTurnPicker()
	a.shellPicker = a.newShellPicker()
	a.stashes = a.newStashPicker()
	a.palette = a.newCommandPalette("Commands", &a.commands, a.chooseCommand)
	a.search = newLiveSearch(&a.stack, theme, glyphs, a.tasks, a.shell, a.flashPrompt)
	a.search.prompts = a.prompts
	a.reader.pane.prompts = a.prompts
	a.reader.pane.find.prompts = a.prompts
	a.confirm = &confirmPrompt{stack: &a.stack, theme: theme, glyphs: glyphs, session: &a.lifecycle.state}
	a.search.listen()
	a.setWindowTitle()
}

func (a *app) wireTranscript(transcript *transcriptView) {
	transcript.keys = transcriptKeys(a.settings.UI.VimMode)
	transcript.reader = a.reader
	transcript.openOutput = func(entry *transcriptEntry) {
		if a.transcript == transcript && !a.stack.hasModal() {
			a.readEntry(entry, readerOutput)
		}
	}
	a.prompt.transcript = transcript
	transcript.OnCopy(func(err error) {
		if err != nil {
			a.prompt.flash("copy failed: "+statusLineText(err.Error()), 3*time.Second)
			return
		}
		a.prompt.flash("copied transcript text", 2*time.Second)
	})
}

func (a *app) buildSessionPicker(theme kit.Theme, glyphs kit.Glyphs, replayPolicy mutation.ReplayPolicy) {
	a.sessions = &sessionBrowser{
		deliveries: make(map[string]*agentDelivery), agentDrafts: make(map[agentTarget]base.EditorSnapshot),
		promptDrafts: make(map[string]promptDraft),
		runtime:      a.runtime, workbench: a.workbench, replayPolicy: replayPolicy,
		session: &a.lifecycle.state, tasks: a.tasks, stack: &a.stack, theme: theme, glyphs: glyphs,
		clipboard: a.loop.Clipboard(), notify: a.message, adoptCurrent: func(session conversation.Session) { a.lifecycle.setActiveSession(session) },
		switchTo:     a.lifecycle.switchSession,
		presentation: func() blockPresentation { return a.transcript.blockPresentation().passive() },
	}
	a.sessions.agentEdits = newDraftSession(a.sessions.catalogNotice)
}

func (a *app) Element() scene.Element { return a.stack.Element() }

func (a *app) Close(ctx context.Context) error {
	if a.closed {
		return a.closeErr
	}
	closeErr := errors.Join(a.runtimeErr, a.runs.settleOpeningForShutdown())
	a.closed = true
	a.scope.Close()
	shutdown := a.runs.planShutdown(closeErr == nil)
	a.runs.dropStream()
	a.operations.Close()
	if a.screens.mcp.form != nil {
		a.screens.mcp.closeMCPForm(a.screens.mcp.form)
	}
	if a.composer.stopObserving != nil {
		a.composer.stopObserving()
	}
	a.composer.drafts.cancel()
	closeErr = errors.Join(closeErr, a.composer.persistDraft())
	closeErr = errors.Join(closeErr, a.composer.drafts.writer.Close())
	closeErr = errors.Join(closeErr, a.runs.finishShutdown(ctx, shutdown))
	a.transcript.Close()
	closeErr = errors.Join(closeErr, a.media.releaseErr)
	if a.reader != nil {
		a.reader.shutdown()
		a.reviewReader.shutdown()
	}
	a.runs.stopClock()
	closeErr = errors.Join(closeErr, a.operations.Failure())
	a.closeErr = closeErr
	return closeErr
}

func (a *app) submit() {
	message, err := a.composer.message()
	if err != nil {
		a.message(err.Error())
		return
	}
	if !message.HasInput() {
		a.sendNextQueuedIfBusy()
		return
	}
	if name, arg, command := parseSlashCommand(message.Text); command {
		if a.prompts.parked() {
			a.message("answer the pending request before running a command")
			return
		}
		a.runCommand(name, arg, func() {
			a.composer.replaceDraft(message.WithText(""))
		})
		return
	}
	a.dispatchPrompt(message)
}

func (a *app) dispatchPrompt(message authoring.Message) {
	if err := a.validateMessageCapabilities(message); err != nil {
		a.message(err.Error())
		return
	}
	if a.operations.Active(sessionChangeOperation) {
		a.message(sessionChangeOperation.busy().Error())
		return
	}
	if a.lifecycle.state.freshness == sessionMissing {
		a.message(errSessionRequiredForPrompt.Error())
		return
	}
	if a.lifecycle.state.current.Sealed() {
		a.message("this session can't take new messages · " + firstKey(a.keys.application, newSession) + " starts another with this draft")
		return
	}
	commandID := mutation.NewCommandID()
	sessionID, options := a.lifecycle.state.current.ID, a.options
	if err := a.composer.commitAuthoring(func() error {
		_, err := a.queue.EnqueueCommand(commandID, sessionID, message, options)
		return err
	}); err != nil {
		a.reportWorkbenchIssue(workbenchRunOutbox, err)
		a.message("prompt submission blocked: " + err.Error())
		return
	}
	a.reportWorkbenchIssue(workbenchRunOutbox, nil)
	if a.runs.runAdmissionBlocked() {
		a.runs.enqueueDeferredPrompt()
		return
	}
	a.sessions.dismissCatalog()
	a.screens.options.models.dialog.Dismiss()
	a.composer.replaceDraft(authoring.Message{})
	if !a.runs.drainQueue() {
		a.runs.syncQueue()
	}
}

func (a *app) sendNextQueuedIfBusy() {
	if !a.runs.conversation().Busy() || a.prompts.parked() {
		return
	}
	id, ok := a.queue.Snapshot(a.lifecycle.state.current.ID).Next()
	if !ok {
		return
	}
	if err := a.queueEditor.sendQueuedNow(id); err != nil {
		a.message(err.Error())
	}
}

func (a *app) message(label string) {
	if a.runs.conversation().Phase() == conversation.Running {
		a.flashPrompt(label)
		return
	}
	a.status.notify(label)
}

func (a *app) flashPrompt(label string) {
	a.prompt.flash(statusLineText(label), 3*time.Second)
}

func (a *app) terminalClosed() bool { return a.closed }

func (a *app) currentTranscript() *transcriptView { return a.transcript }

func (a *app) presentTranscript(transcript *transcriptView) *transcriptView {
	a.timeline.dialog.Dismiss()
	previous := a.transcript
	a.transcript = transcript
	a.wireTranscript(transcript)
	if err := a.shell.SetTranscript(transcript); err != nil {
		a.message("could not focus the prompt: " + err.Error())
	}
	a.search.listen()
	return previous
}

func (a *app) enterSessionHealth() {
	a.workbenchHealth.enterSession()
	a.status.setProblem(a.workbenchHealth.problem())
}

func (a *app) presentOptions() {
	a.prompt.SetOptions(a.displayOptions())
}
