package skillauthoring

import (
	"context"
	"encoding/json/jsontext"
	json "encoding/json/v2"
	"errors"
	"fmt"
	"io/fs"
	"os"

	"github.com/Tangerg/flame/sdk/go/filesystem"
)

type publicationState string

const (
	publicationPrepared  publicationState = "prepared"
	publicationPublished publicationState = "published"
	publicationRefused   publicationState = "refused"
)

type publicationProof struct {
	FileID   string `json:"fileId"`
	Revision string `json:"revision"`
}

type publicationRecord struct {
	Binding string            `json:"binding"`
	State   publicationState  `json:"state"`
	Proof   *publicationProof `json:"proof,omitzero"`
}

func (r publicationRecord) validate() error {
	switch r.State {
	case publicationPrepared:
		if r.Binding != "" && r.Proof != nil && r.Proof.FileID != "" && r.Proof.Revision != "" {
			return nil
		}
	case publicationPublished, publicationRefused:
		if r.Binding != "" && r.Proof == nil {
			return nil
		}
	}
	return errors.New("skill publication: invalid retained publication record")
}

const maxReceiptBytes = 4 << 10

type publicationReceipt struct {
	root   *os.Root
	review string
}

func (r publicationReceipt) load(ctx context.Context) (publicationRecord, bool, error) {
	var record publicationRecord
	data, err := filesystem.In(r.root, r.review).Read(ctx, maxReceiptBytes)
	if errors.Is(err, fs.ErrNotExist) {
		return record, false, nil
	}
	if err != nil {
		return record, false, fmt.Errorf("skill publication: read receipt: %w", err)
	}
	if err := json.Unmarshal(data, &record, json.RejectUnknownMembers(true)); err != nil {
		return publicationRecord{}, false, fmt.Errorf("skill publication: decode receipt: %w", err)
	}
	return record, true, record.validate()
}

func (r publicationReceipt) save(record publicationRecord) error {
	data, err := json.Marshal(record, jsontext.WithIndent("  "), json.Deterministic(true))
	if err != nil {
		return fmt.Errorf("skill publication: encode receipt: %w", err)
	}
	// A publication must record its outcome even if the request has ended.
	return replaceFile(context.Background(), r.root, r.review, data, filesystem.PrivateFileMode)
}
