package terminal

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/Tangerg/flame/apps/cli/internal/application/workbench"
	"github.com/Tangerg/flame/apps/cli/internal/domain/authoring"
	"github.com/Tangerg/oolong/ui/base"
	"github.com/Tangerg/oolong/ui/core/program"
	"github.com/Tangerg/oolong/ui/core/text"
	"github.com/dustin/go-humanize"
)

const fileElement base.ElementKind = 1

const draftPersistenceDelay = 150 * time.Millisecond

type composerContent struct {
	completedEditor
	ctx      context.Context
	local    *localFiles
	validate func(authoring.Message) error
}

type promptComposer struct {
	composerContent
	stopObserving  func()
	drafts         draftAutosave
	recall         *promptHistoryCursor
	workbench      *workbench.Store
	editor         *draftEditor
	terminal       program.Session
	localDirectory string
	session        *sessionState

	after   func(time.Duration, func()) func()
	closed  func() bool
	notices notices
	flash   func(string)
	report  func(workbenchConcern, error)
	cleared func()
	busy    func() bool
}

func (c *composerContent) resolveAttachment(path string) (authoring.Attachment, error) {
	files, err := c.local.files()
	if err != nil {
		return authoring.Attachment{}, err
	}
	current, err := c.message()
	if err != nil {
		return authoring.Attachment{}, err
	}
	item, err := files.Resolve(c.ctx, path)
	if err != nil {
		if file, ok := errors.AsType[*fs.PathError](err); ok {
			// A long folder name must not push the cause out of a short notice.
			return authoring.Attachment{}, fmt.Errorf("%w · %s %s", file.Err, file.Op, filepath.Base(file.Path))
		}
		return authoring.Attachment{}, err
	}
	if err := c.validate(authoring.Message{Attachments: []authoring.PlacedAttachment{{Attachment: item, SpaceAfter: true}}}); err != nil {
		return authoring.Attachment{}, err
	}
	current.Attachments = append(current.Attachments, authoring.PlacedAttachment{Attachment: item, Offset: len(current.Text), SpaceAfter: true})
	if err := validateEditorDraft(current); err != nil {
		return authoring.Attachment{}, err
	}
	return item, nil
}

func attachmentNotice(item authoring.Attachment) string {
	return "attached " + attachmentLabel(filepathBase(item.Name)) + " · " + item.MIMEType
}

func (c *composerContent) attachPath(path string, accept func(), notify func(string)) error {
	item, err := c.resolveAttachment(path)
	if err != nil {
		return err
	}
	if accept != nil {
		accept()
	}
	c.Controller().InsertElement(fileSpec(item, true))
	notify(attachmentNotice(item))
	return nil
}

func (c *promptComposer) removeAttachment(argument string) error {
	name, err := c.detach(argument)
	if err != nil {
		return err
	}
	if name == "" {
		c.flash("removed all attachments")
		return nil
	}
	c.flash("detached " + attachmentLabel(name))
	return nil
}

// An inline file is one cursor step. Keep its label short enough to read
// beside the request, independent of the terminal width and undo history.
func attachmentLabel(name string) string {
	const columns = 48
	name = text.Printable(text.SingleLine(name))
	path := text.Line{{Text: name}}
	if path.Width() <= columns {
		return name
	}
	// Across workspaces and packages the first folder often tells apart
	// files with the same name and parent. Keep it if the name still fits.
	if folder, _, ok := strings.Cut(name, "/"); ok && folder != "" {
		lead := text.Width(folder) + 1
		if lead <= columns/3 && lead+2+text.Width(filepathBase(name)) <= columns {
			return folder + "/" + pathEnd(path, columns-lead, "…").String()
		}
	}
	return pathEnd(path, columns, "…").String()
}

func fileSpec(item authoring.Attachment, space bool) base.ElementSpec {
	return base.ElementSpec{Kind: fileElement, Text: "@" + attachmentLabel(item.Name), Value: item, SpaceAfter: space}
}

func installMessage(editor *base.Editor, message authoring.Message) {
	items := make([]base.InlineElement, 0, len(message.Attachments))
	for _, file := range message.Attachments {
		items = append(items, base.InlineElement{At: file.Offset, Spec: fileSpec(file.Attachment, file.SpaceAfter)})
	}
	editor.ResetContent(message.Text, items)
}

func (c *composerContent) detach(argument string) (string, error) {
	argument = strings.TrimSpace(argument)
	if argument == "" {
		return "", errors.New("/detach needs a file name, number, or all")
	}
	elements := c.Controller().Elements()
	if len(elements) == 0 {
		return "", errors.New("the composer has no attachments")
	}
	if isAllArgument(argument) {
		c.Controller().RemoveElements(fileElement)
		return "", nil
	}
	element, item, err := findAttachment(elements, argument)
	if err != nil {
		return "", err
	}
	c.Controller().RemoveElement(element.ID)
	return item.Name, nil
}

type composerAttachment struct {
	element base.Element
	item    authoring.Attachment
}

func composerAttachments(elements []base.Element) []composerAttachment {
	attached := make([]composerAttachment, 0, len(elements))
	for _, element := range elements {
		item, ok := element.ID.Value().(authoring.Attachment)
		if !ok || element.Kind != fileElement {
			continue
		}
		attached = append(attached, composerAttachment{element: element, item: item})
	}
	return attached
}

func findAttachment(elements []base.Element, argument string) (base.Element, authoring.Attachment, error) {
	attached := composerAttachments(elements)
	if position, err := strconv.Atoi(argument); err == nil {
		if position > 0 && position <= len(attached) {
			match := attached[position-1]
			return match.element, match.item, nil
		}
		return base.Element{}, authoring.Attachment{}, fmt.Errorf("attachment %q is not in the composer", argument)
	}
	if matches := matchingAttachments(attached, func(item authoring.Attachment) bool { return argument == item.Name }); len(matches) > 0 {
		return uniqueAttachment(argument, matches)
	}
	if matches := matchingAttachments(attached, func(item authoring.Attachment) bool { return argument == filepathBase(item.Name) }); len(matches) > 0 {
		return uniqueAttachment(argument, matches)
	}
	return base.Element{}, authoring.Attachment{}, fmt.Errorf("attachment %q is not in the composer", argument)
}

func matchingAttachments(attached []composerAttachment, matches func(authoring.Attachment) bool) []composerAttachment {
	selected := make([]composerAttachment, 0, len(attached))
	for _, candidate := range attached {
		if matches(candidate.item) {
			selected = append(selected, candidate)
		}
	}
	return selected
}

func uniqueAttachment(argument string, matches []composerAttachment) (base.Element, authoring.Attachment, error) {
	if len(matches) != 1 {
		return base.Element{}, authoring.Attachment{}, fmt.Errorf("attachment %q is ambiguous; use its number or full name", argument)
	}
	return matches[0].element, matches[0].item, nil
}

func filepathBase(path string) string {
	if at := strings.LastIndexAny(path, "/\\"); at >= 0 {
		return path[at+1:]
	}
	return path
}

func attachmentLines(message authoring.Message) []string {
	lines := make([]string, 0, len(message.Attachments))
	for i, item := range message.Attachments {
		lines = append(lines, fmt.Sprintf("%d. %s · %s · %s", i+1, item.Name, item.MIMEType, humanize.IBytes(uint64(item.Size))))
	}
	return lines
}

func (c *composerContent) message() (authoring.Message, error) {
	return contentMessage(c.Controller().Snapshot().Content)
}

// Inline files travel separately from the command text on submission.
func (c *composerContent) slashCommand() (name, argument string, ok bool) {
	value, _ := c.Controller().Snapshot().Content.Split()
	return parseSlashCommand(value)
}

func newDraftSession(to notices) *base.EditSession {
	return base.NewEditSession(base.EditSessionConfig{AcceptElements: func(content base.EditContent) bool {
		if _, err := contentMessage(content); err != nil {
			to.warn(err.Error())
			return false
		}
		return true
	}})
}

func validateEditorDraft(message authoring.Message) error {
	err := message.ValidateDraft()
	if duplicate, ok := errors.AsType[*authoring.AlreadyAttached](err); ok {
		if name := attachmentLabel(duplicate.Name); name != duplicate.Name {
			return fmt.Errorf("already attached · %s", name)
		}
	}
	return err
}

func contentMessage(content base.EditContent) (authoring.Message, error) {
	value, items := content.Split()
	message := authoring.Message{Text: value}
	for _, element := range items {
		item, ok := element.Spec.Value.(authoring.Attachment)
		if !ok || element.Spec.Kind != fileElement {
			return authoring.Message{}, fmt.Errorf("unexpected prompt element %q", element.Spec.Text)
		}
		message.Attachments = append(message.Attachments, authoring.PlacedAttachment{Attachment: item, Offset: element.At, SpaceAfter: element.Spec.SpaceAfter})
	}
	if len(message.Attachments) > 0 {
		if err := validateEditorDraft(message); err != nil {
			return authoring.Message{}, err
		}
	}
	return message, nil
}

// vacant reports a composer that can take a prompt back without replacing what
// the user is writing or reading.
func (c *promptComposer) vacant() bool { return c.recall == nil && c.Controller().Empty() }

// The history entry has its own editor until an edit or submission commits it.
// The original editor keeps its selection, inline elements and undo sequence.
func (c *promptComposer) draftEditor() completedEditor {
	if c.recall != nil {
		return c.recall.Draft().editor
	}
	return c.completedEditor
}

func (c *promptComposer) unsentDraft() (workbench.Draft, error) {
	return editorDraft(c.draftEditor().Controller())
}

func editorDraft(editor *base.Editor) (workbench.Draft, error) {
	snapshot := editor.Snapshot()
	message, err := contentMessage(snapshot.Content)
	if err != nil || message.IsEmpty() {
		return workbench.Draft{}, err
	}
	draft := workbench.Draft{Message: message}
	cursor := snapshot.Cursor
	anchor := cursor
	if start, end, selected := editor.Selection(); selected {
		anchor = start
		if cursor.Compare(start) == 0 {
			anchor = end
		}
	} else if cursor.Compare(draftEnd(snapshot.Content.Text())) == 0 {
		// A missing position already opens at the end, including in older records.
		return draft, nil
	}
	files := composerAttachments(editor.Elements())
	draft.Selection = &workbench.DraftSelection{
		Anchor:       savedDraftPoint(anchor, files),
		Cursor:       savedDraftPoint(cursor, files),
		PreferRowEnd: cursor.Affinity == text.Backward,
	}
	return draft, nil
}

// Stored positions count full labels. Only the editor sees shortened paths.
// Elements are atomic, so neither endpoint can fall inside a label.
func (a composerAttachment) hiddenBytes() int {
	name := text.Printable(text.SingleLine(a.item.Name))
	return len("@") + len(name) - len(a.element.Text())
}

func savedDraftPoint(pos text.Position, files []composerAttachment) workbench.DraftPoint {
	point := workbench.DraftPoint{Line: pos.Line, Byte: pos.Byte}
	for _, file := range files {
		if pos.Line == file.element.Line && pos.Byte >= file.element.End {
			point.Byte += file.hiddenBytes()
		}
	}
	return point
}

func editorPosition(point workbench.DraftPoint, files []composerAttachment) text.Position {
	pos := text.Position{Line: point.Line, Byte: point.Byte}
	for _, file := range files {
		if pos.Line == file.element.Line && pos.Byte > file.element.Start {
			pos.Byte -= file.hiddenBytes()
		}
	}
	return pos
}

func draftEnd(value string) text.Position {
	lastLine := strings.LastIndexByte(value, '\n') + 1
	return text.Position{Line: strings.Count(value, "\n"), Byte: len(value) - lastLine}
}

func installDraft(editor *base.Editor, draft workbench.Draft) {
	installMessage(editor, draft.Message)
	restoreDraftSelection(editor, draft.Selection)
}

func restoreDraftSelection(editor *base.Editor, selection *workbench.DraftSelection) {
	if selection == nil {
		return
	}
	files := composerAttachments(editor.Elements())
	if selection.Anchor != selection.Cursor {
		editor.SetCursor(editorPosition(selection.Anchor, files))
		editor.Anchor()
	}
	cursor := editorPosition(selection.Cursor, files)
	if selection.PreferRowEnd {
		cursor.Affinity = text.Backward
	}
	editor.SetCursor(cursor)
}

func (c *promptComposer) persistDraft() error {
	c.drafts.cancel()
	draft, err := c.unsentDraft()
	if err == nil {
		err = c.saveDraft(draft)
	}
	c.report(workbenchDraft, err)
	return err
}

type draftAutosave struct {
	writer  *draftPersistence
	pending func()
}

func (d *draftAutosave) schedule(after func(time.Duration, func()) func(), capture func() (string, workbench.Draft, error), report func(error)) {
	d.cancel()
	d.pending = after(draftPersistenceDelay, func() {
		d.pending = nil
		sessionID, draft, err := capture()
		if err != nil {
			report(err)
			return
		}
		if err := d.writer.Schedule(sessionID, draft); err != nil {
			report(err)
		}
	})
}

func (d *draftAutosave) cancel() {
	if d.pending == nil {
		return
	}
	d.pending()
	d.pending = nil
}

func (c *promptComposer) scheduleDraftPersistence() {
	if c.closed() {
		return
	}
	c.drafts.schedule(c.after, func() (string, workbench.Draft, error) {
		draft, err := c.unsentDraft()
		return c.session.Info.ID, draft, err
	}, func(err error) { c.report(workbenchDraft, err) })
}

func (c *promptComposer) saveDraft(draft workbench.Draft) error {
	sessionID := c.session.Info.ID
	return c.commitAuthoring(func() error {
		if sessionID == "" {
			return nil
		}
		return c.workbench.SaveDraft(sessionID, draft)
	})
}

func (c *promptComposer) commitAuthoring(apply func() error) error {
	err := c.drafts.writer.Commit(apply)
	if err == nil {
		c.drafts.cancel()
	}
	return err
}

func (c *promptComposer) recoverDraft(message authoring.Message) error {
	c.replaceDraft(message)
	return c.persistDraft()
}

func (c *promptComposer) replaceDraft(message authoring.Message) {
	c.restoreDraft(workbench.Draft{Message: message})
}

func (c *promptComposer) restoreDraft(draft workbench.Draft) {
	c.recall = nil
	installDraft(c.Controller(), draft)
	c.cleared()
}
