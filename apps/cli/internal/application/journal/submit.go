package journal

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	json "encoding/json/v2"
	"errors"
	"fmt"

	"github.com/Tangerg/flame/apps/cli/internal/application/mutation"
	framevalue "github.com/Tangerg/frame/sdk/go/value"
)

// Write is one action of the user.
type Write struct {
	Method string
	// Action tells which earlier command has to come to its end first. A command
	// that creates something names all that the user asks for, but not the
	// versions that this was decided on. One that changes something names only
	// what it changes.
	Action any
	// Request is the whole request of a change, because an earlier one answers
	// only for exactly the same. It can hold a secret, which even a digest would
	// make testable offline, so only this process remembers it.
	Request any
	Restore *RestoreSelection
	Plugin  *PluginCall
}

// Unanswered names a command whose end nobody has seen.
type Unanswered struct {
	Entry Entry
	Cause error
}

func (u *Unanswered) Error() string {
	return fmt.Sprintf("it is not known whether it took effect (command %s): %v", u.Entry.ID, u.Cause)
}

func (u *Unanswered) Unwrap() error { return u.Cause }

var errNeverAnswered = mutation.Unsettled(errors.New("an earlier attempt had no answer"))

// Submit carries out an action once. A repeated action first settles what an
// earlier attempt left without a known end.
func (j *Journal) Submit[T any](ctx context.Context, write Write, delivery mutation.Delivery[T]) (T, error) {
	var none T
	for {
		entry, err := j.reserve(write)
		if err == nil {
			result, err := delivery.Begin(ctx, entry.Command)
			return result, j.finish(entry, err)
		}
		earlier, found := errors.AsType[*Unanswered](err)
		if !found {
			return none, err
		}
		same, err := j.answers(earlier.Entry.ID, write)
		if err != nil {
			return none, err
		}
		result, err := j.Withdraw(ctx, earlier.Entry, delivery.Settlement)
		switch {
		case !mutation.Ended(err):
			return none, err
		case mutation.Done(err) && same:
			return result, err
		}
	}
}

// answers reports whether the result of a recorded command is also that of the
// write.
func (j *Journal) answers(earlier mutation.CommandID, write Write) (bool, error) {
	if write.Request == nil {
		return true, nil
	}
	digest, err := fingerprint(earlier, write.Method, write.Request)
	j.mu.Lock()
	defer j.mu.Unlock()
	return err == nil && j.requests[earlier] == digest, err
}

// Withdraw finds out how a recorded command ended, or keeps it from ever taking
// effect. It is no longer recorded after that.
func (j *Journal) Withdraw[T any](ctx context.Context, entry Entry, settlement mutation.Settlement[T]) (T, error) {
	if err := j.claim(entry.ID); err != nil {
		var none T
		return none, err
	}
	found, err := settlement.Withdraw(ctx, entry.Command)
	return found, j.finish(entry, err)
}

// Reserve records a command before it is sent and until its end is known. It
// refuses with *Unanswered while the same action still has one.
func (j *Journal) Reserve[T any](write Write, send func(mutation.Command) (T, error)) (T, error) {
	entry, err := j.reserve(write)
	if err != nil {
		var none T
		return none, err
	}
	result, err := send(entry.Command)
	return result, j.finish(entry, err)
}

func (j *Journal) reserve(write Write) (Entry, error) {
	entry := Entry{Command: j.policy.NewCommand(), Method: write.Method, Restore: write.Restore, Plugin: write.Plugin}
	j.mu.Lock()
	defer j.mu.Unlock()
	if write.Action != nil {
		earlier, err := j.findLocked(write.Method, write.Action)
		if err != nil {
			return Entry{}, err
		}
		if earlier != nil {
			return Entry{}, &Unanswered{Entry: *earlier, Cause: errNeverAnswered}
		}
		if entry.Action, err = fingerprint(entry.ID, write.Method, write.Action); err != nil {
			return Entry{}, err
		}
	}
	if write.Request != nil {
		digest, err := fingerprint(entry.ID, write.Method, write.Request)
		if err != nil {
			return Entry{}, err
		}
		j.requests[entry.ID] = digest
	}
	if err := j.storage.Add(entry); err != nil {
		delete(j.requests, entry.ID)
		return Entry{}, err
	}
	j.inFlight[entry.ID] = true
	return entry, nil
}

// fingerprint is keyed by the command, so the digests of two commands say
// nothing about each other.
func fingerprint(id mutation.CommandID, method string, value any) (string, error) {
	encoded, err := json.Marshal(value)
	if err != nil {
		return "", err
	}
	document, err := framevalue.ParseJSON(encoded)
	if err != nil {
		return "", err
	}
	digest := hmac.New(sha256.New, []byte(id))
	digest.Write([]byte(method))
	digest.Write([]byte{0})
	digest.Write(document.Bytes())
	return hex.EncodeToString(digest.Sum(nil)), nil
}
