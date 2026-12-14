package terminal

import (
	"context"
	"errors"
	"fmt"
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
	ctx         context.Context
	attachments *attachment.Resolver
	validate    func(authoring.Message) error
}

type promptComposer struct {
	composerContent
	stopObserving  func()
	drafts         draftAutosave
	recall         *promptHistoryCursor
	recalling      bool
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
	if err := c.validate(authoring.Message{Attachments: []authoring.PlacedAttachment{{Attachment: item, SpaceAfter: true}}}); err != nil {
		return attachmentInsertion{}, err
	}
	current.Attachments = append(current.Attachments, authoring.PlacedAttachment{Attachment: item, Offset: len(current.Text), SpaceAfter: true})
	if err := current.ValidateDraft(); err != nil {
		return attachmentInsertion{}, err
	}
	return attachmentInsertion{item: item, count: len(current.Attachments)}, nil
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
	c.notify(insertion.notice())
	return nil
}

func (c *promptComposer) removeAttachment(argument string) error {
	name, err := c.detach(argument)
	if err != nil {
		return err
	}
	if name == "" {
		c.notify("removed all attachments")
		return nil
	}
	c.notify("detached " + name)
	return nil
}

func (c *composerContent) attach(item authoring.Attachment, replace *base.Token) {
	editor := c.Controller()
	spec := fileSpec(item, true)
	if replace == nil {
		editor.InsertElement(spec)
		return
	}
	editor.ReplaceElement(replace.Line, replace.PrefixStart(), replace.End, spec)
}

func fileSpec(item authoring.Attachment, space bool) base.ElementSpec {
	return base.ElementSpec{Kind: fileElement, Text: "@" + item.Name, Value: item, SpaceAfter: space}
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

func findAttachment(elements []base.Element, argument string) (base.Element, authoring.Attachment, error) {
	attached := make([]composerAttachment, 0, len(elements))
	for _, element := range elements {
		item, ok := element.ID.Value().(authoring.Attachment)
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
	return contentMessage(c.Controller().Snapshot().Content)
}

func newDraftSession(notify func(string)) *base.EditSession {
	return base.NewEditSession(base.EditSessionConfig{AcceptElements: func(content base.EditContent) bool {
		if _, err := contentMessage(content); err != nil {
			notify(err.Error())
			return false
		}
		return true
	}})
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
		if err := message.ValidateDraft(); err != nil {
			return authoring.Message{}, err
		}
	}
	return message, nil
}

// History recall is a preview until the user edits or submits the recalled prompt.
func (c *promptComposer) unsentDraft() (authoring.Message, error) {
	if c.recall != nil {
		return contentMessage(c.recall.Draft().Content)
	}
	return c.message()
}

func (c *promptComposer) persistDraft() error {
	c.drafts.cancel()
	message, err := c.unsentDraft()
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
		message, err := c.unsentDraft()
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
	c.recall = nil
	installMessage(c.Controller(), message)
	c.cleared()
}

func (c *promptComposer) moveHistory(steps int) bool {
	cursor := c.recall
	if cursor == nil {
		if steps < 0 {
			return false
		}
		history := base.BrowseHistory(c.workbench.History(), c.Controller().Snapshot())
		cursor = &history
	}
	offset, total := cursor.Position()
	target := min(offset+steps, total)
	if target == offset {
		return c.recall != nil
	}
	if target <= 0 {
		c.leaveHistory()
		return true
	}
	var message authoring.Message
	for offset < target {
		message, _ = cursor.Back()
		offset++
	}
	for offset > target {
		message, _ = cursor.Forward()
		offset--
	}
	c.recall = cursor
	c.recallMessage(message)
	return true
}

func (c *promptComposer) recallMessage(message authoring.Message) {
	c.recalling = true
	defer func() { c.recalling = false }()
	installMessage(c.Controller(), message)
	c.cleared()
}

func (c *promptComposer) leaveHistory() {
	draft := c.recall.Draft()
	c.recall = nil
	c.Controller().Restore(draft)
	c.cleared()
}
