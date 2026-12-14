package terminal

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/Tangerg/flame/apps/cli/internal/adapter/filesystem/attachment"
	"github.com/Tangerg/flame/apps/cli/internal/application/workbench"
	"github.com/Tangerg/flame/apps/cli/internal/domain/authoring"
	"github.com/Tangerg/oolong/ui/base"
	"github.com/Tangerg/oolong/ui/core/program"
	"github.com/Tangerg/oolong/ui/kit"
)

const fileElement base.ElementKind = 1

const draftPersistenceDelay = 150 * time.Millisecond

type composerContent struct {
	*kit.Editor
	chips       map[base.ElementID]authoring.Attachment
	ctx         context.Context
	attachments *attachment.Resolver
	validate    func(authoring.Message) error
}

func (c *composerContent) Controller() *base.Editor {
	if c.Editor == nil {
		c.Editor = kit.NewEditor(kit.EditorConfig{})
	}
	return c.Editor.Controller()
}

type promptComposer struct {
	composerContent
	observe        func()
	drafts         draftAutosave
	recall         historyCursor
	workbench      *workbench.Store
	editor         *draftEditor
	terminal       program.Session
	localDirectory string
	session        *sessionState
	appendNote     func(label, body string)

	after   func(time.Duration, func()) func()
	closed  func() bool
	notify  func(string)
	report  func(workbenchConcern, error)
	cleared func()
	busy    func() bool
}

type attachmentInsertion struct {
	item  authoring.Attachment
	count int
}

type historyCursor struct {
	entries  []authoring.Message
	offset   int
	original composerDraft
}

func (h *historyCursor) reset() {
	*h = historyCursor{}
}

// A draft stays in its original editor session. History and the runtime
// receive only the message projection, never editor identities.
type composerDraft struct {
	content base.EditContent
	caret   base.Caret
	chips   map[base.ElementID]authoring.Attachment
}

func (c *composerContent) capture() composerDraft {
	editor := c.Controller()
	snapshot := editor.Session().Capture(0, len(editor.Text()))
	draft := composerDraft{content: snapshot, caret: editor.Cursor()}
	for _, id := range snapshot.ElementIDs() {
		if file, ok := c.chips[id]; ok {
			if draft.chips == nil {
				draft.chips = make(map[base.ElementID]authoring.Attachment)
			}
			draft.chips[id] = file
		}
	}
	return draft
}

func (c *composerContent) restore(draft composerDraft) {
	editor := c.Controller()
	c.chips = draft.chips
	editor.SetContent(draft.content)
	editor.ForgetHistory()
	editor.SetCursor(draft.caret)
}

func (c *composerContent) releaseUnusedAttachments() {
	if len(c.chips) == 0 {
		return
	}
	retained := c.Controller().RetainedElementIDs()
	for id := range c.chips {
		if !slices.Contains(retained, id) {
			delete(c.chips, id)
		}
	}
}

func (c *composerContent) resolveAttachment(path string) (attachmentInsertion, error) {
	if c.attachments == nil {
		return attachmentInsertion{}, errors.New("attachments are unavailable in this session")
	}
	current, err := c.message()
	if err != nil {
		return attachmentInsertion{}, err
	}
	item, err := c.attachments.Resolve(c.ctx, path)
	if err != nil {
		return attachmentInsertion{}, err
	}
	if err := c.validate(authoring.Message{Attachments: []authoring.Attachment{item}}); err != nil {
		return attachmentInsertion{}, err
	}
	for _, attached := range current.Attachments {
		if attached.Path == item.Path {
			return attachmentInsertion{}, fmt.Errorf("%s is already attached", item.Name)
		}
	}
	if len(current.Attachments) >= authoring.MaxMessageAttachments {
		return attachmentInsertion{}, fmt.Errorf("a prompt accepts at most %d attachments", authoring.MaxMessageAttachments)
	}
	return attachmentInsertion{item: item, count: len(current.Attachments) + 1}, nil
}

func (i attachmentInsertion) notice() string {
	return fmt.Sprintf("attached %s · %s · %d/%d", i.item.Name, i.item.MimeType, i.count, authoring.MaxMessageAttachments)
}

func (c *promptComposer) addAttachment(path string, replace *base.Token) error {
	insertion, err := c.resolveAttachment(path)
	if err != nil {
		return err
	}
	c.attach(insertion.item, replace)
	c.scheduleDraftPersistence()
	c.notify(insertion.notice())
	return nil
}

func (c *promptComposer) removeAttachment(argument string) error {
	name, err := c.detach(argument)
	if err != nil {
		return err
	}
	c.scheduleDraftPersistence()
	if name == "" {
		c.notify("removed all attachments")
		return nil
	}
	c.notify("detached " + name)
	return nil
}

func (c *composerContent) attach(item authoring.Attachment, replace *base.Token) {
	editor := c.Controller()
	label := "@" + item.Name
	var element base.Element
	if replace == nil {
		element = editor.InsertElement(fileElement, label)
	} else {
		element = editor.ReplaceElement(replace.Line, replace.Start-len(replace.Trigger.Prefix), replace.End, fileElement, label)
	}
	if c.chips == nil {
		c.chips = make(map[base.ElementID]authoring.Attachment)
	}
	c.chips[element.ID] = item
}

func (c *composerContent) insertAttachments(items []authoring.Attachment) {
	for _, item := range items {
		c.attach(item, nil)
	}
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
		for _, element := range elements {
			if element.Kind == fileElement {
				c.Controller().RemoveElement(element.ID)
			}
		}
		return "", nil
	}
	element, item, err := c.find(elements, argument)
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

func (c *composerContent) find(elements []base.Element, argument string) (base.Element, authoring.Attachment, error) {
	attached := make([]composerAttachment, 0, len(elements))
	for _, element := range elements {
		item, ok := c.chips[element.ID]
		if !ok || element.Kind != fileElement {
			continue
		}
		attached = append(attached, composerAttachment{element: element, item: item})
	}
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

func (c *promptComposer) showAttachments() {
	message, err := c.message()
	if err != nil {
		c.notify(err.Error())
		return
	}
	if len(message.Attachments) == 0 {
		c.notify("the composer has no attachments")
		return
	}
	c.appendNote("attachments", strings.Join(attachmentLines(message), "\n"))
}

func attachmentLines(message authoring.Message) []string {
	lines := make([]string, 0, len(message.Attachments))
	for i, item := range message.Attachments {
		lines = append(lines, fmt.Sprintf("%d. %s · %s · %d bytes", i+1, item.Name, item.MimeType, item.Size))
	}
	return lines
}

func (c *composerContent) message() (authoring.Message, error) {
	editor := c.Controller()
	var message authoring.Message
	var missing error
	message.Text = editor.Session().Capture(0, len(editor.Text())).Project(func(id base.ElementID, kind base.ElementKind, label string) string {
		if kind != fileElement {
			return label
		}
		if item, ok := c.chips[id]; ok {
			message.Attachments = append(message.Attachments, item)
		} else {
			missing = fmt.Errorf("attachment chip %q lost its backing value", label)
		}
		return ""
	})
	if missing != nil {
		return authoring.Message{}, missing
	}
	return message, nil
}

func (c *promptComposer) clearComposer() {
	c.clear()
	c.cleared()
}

// Undo history is dropped so undo cannot bring back a chip whose attachment was
// released.
func (c *composerContent) clear() {
	c.Controller().Clear()
	c.Controller().ForgetHistory()
	clear(c.chips)
}

func (c *promptComposer) persistDraft() error {
	c.drafts.cancel()
	message, err := c.message()
	if err == nil {
		err = c.saveDraft(message)
	}
	c.report(workbenchDraft, err)
	return err
}

type draftAutosave struct {
	writer  *draftPersistence
	pending func()
}

func (d *draftAutosave) schedule(after func(time.Duration, func()) func(), capture func() (string, authoring.Message, error), report func(error)) {
	d.cancel()
	d.pending = after(draftPersistenceDelay, func() {
		d.pending = nil
		sessionID, message, err := capture()
		if err != nil {
			report(err)
			return
		}
		if err := d.writer.Schedule(sessionID, message); err != nil {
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
	c.drafts.schedule(c.after, func() (string, authoring.Message, error) {
		message, err := c.message()
		return c.session.current.ID, message, err
	}, func(err error) { c.report(workbenchDraft, err) })
}

func (c *promptComposer) saveDraft(message authoring.Message) error {
	sessionID := c.session.current.ID
	return c.commitAuthoring(func() error {
		if sessionID == "" {
			return nil
		}
		return c.workbench.SaveDraft(sessionID, message)
	})
}

func (c *promptComposer) commitAuthoring(apply func() error) error {
	err := c.drafts.writer.Commit(apply)
	if err == nil {
		c.drafts.cancel()
	}
	return err
}

func (c *promptComposer) commitDraft(message authoring.Message) error {
	err := c.saveDraft(message)
	c.report(workbenchDraft, err)
	if err != nil {
		return err
	}
	c.replaceDraft(message)
	return nil
}

func (c *promptComposer) recoverDraft(message authoring.Message) error {
	c.replaceDraft(message)
	return c.persistDraft()
}

func (c *promptComposer) replaceDraft(message authoring.Message) {
	c.recall.reset()
	c.restoreComposer(message)
}

func (c *promptComposer) restoreComposer(message authoring.Message) {
	c.clearComposer()
	c.insertMessage(message)
	c.scheduleDraftPersistence()
}

func (c *composerContent) insertMessage(message authoring.Message) {
	c.insertAttachments(message.Attachments)
	if message.Text != "" {
		c.Controller().Insert(message.Text)
	}
}

func (c *promptComposer) recallPrevious() bool {
	cursor := c.recall
	if cursor.offset == 0 {
		cursor.entries = c.workbench.History()
	}
	if cursor.offset == len(cursor.entries) {
		return false
	}
	if cursor.offset == 0 {
		cursor.original = c.capture()
	}
	cursor.offset++
	c.restoreComposer(cursor.entries[len(cursor.entries)-cursor.offset])
	c.recall = cursor
	return true
}

func (c *promptComposer) recallNext() bool {
	cursor := c.recall
	if cursor.offset == 0 {
		return false
	}
	cursor.offset--
	if cursor.offset == 0 {
		c.leaveHistory()
	} else {
		c.restoreComposer(cursor.entries[len(cursor.entries)-cursor.offset])
		c.recall = cursor
	}
	return true
}

func (c *promptComposer) leaveHistory() {
	draft := c.recall.original
	c.recall.reset()
	c.restore(draft)
	c.cleared()
}
