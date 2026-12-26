package skillauthoring

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"

	"github.com/Tangerg/flame/runtime/internal/domain/skills"
	"github.com/Tangerg/flame/runtime/internal/infra/filesystem/skilldocument"
	"github.com/Tangerg/flame/sdk/go/filesystem"
	skillspec "github.com/Tangerg/scope/skills"
)

const publicationStagePrefix = ".skill-publication-"

func (p publication) stagedDirectory() string { return publicationStagePrefix + p.review }

func (p publication) activeDocument() string {
	return filepath.Join(p.proposal.Name, skillspec.SkillFile)
}

func (p publication) preimage(ctx context.Context) ([]byte, error) {
	name := p.proposal.Name
	active, exists, err := readSkill(ctx, p.root, name)
	if err != nil {
		return nil, err
	}
	if digestDocument(active, exists) != p.proposal.Previous {
		return nil, skills.ErrProposalChanged
	}
	if err := requireVacantDirectory(p.root, p.store.archiveDir(name)); err != nil {
		return nil, err
	}
	if p.proposal.Revises() {
		info, err := p.root.Lstat(name)
		if err != nil {
			return nil, err
		}
		if !info.IsDir() {
			return nil, skills.ErrConflict
		}
		return active, nil
	}
	if err := requireVacantDirectory(p.root, name); err != nil {
		return nil, err
	}
	return nil, ensureManagedSkillCapacity(p.root)
}

func (p publication) render(ctx context.Context, original []byte) ([]byte, fs.FileMode, error) {
	frontmatter, mode := proposalFrontmatter(p.proposal), filesystem.SharedFileMode
	if p.proposal.Revises() {
		skill, err := skilldocument.Load(ctx, p.proposal.Name, original)
		if err != nil {
			return nil, 0, err
		}
		info, err := p.root.Stat(p.activeDocument())
		if err != nil {
			return nil, 0, err
		}
		frontmatter, mode = skill.Frontmatter, info.Mode().Perm()
		frontmatter.Description = p.proposal.Description
	}
	content, err := renderDocument(frontmatter, p.proposal.Instructions)
	return content, mode, err
}

func (p publication) prepare(ctx context.Context) (publicationProof, error) {
	original, err := p.preimage(ctx)
	if err != nil {
		return publicationProof{}, err
	}
	content, mode, err := p.render(ctx, original)
	if err != nil {
		return publicationProof{}, err
	}
	if err := ctx.Err(); err != nil {
		return publicationProof{}, err
	}
	directory := p.stagedDirectory()
	if err := p.root.RemoveAll(directory); err != nil {
		return publicationProof{}, err
	}
	if err := p.root.Mkdir(directory, filesystem.SharedDirectoryMode); err != nil {
		return publicationProof{}, err
	}
	document := filepath.Join(directory, skillspec.SkillFile)
	if err := writeFile(p.root, document, content, mode); err != nil {
		return publicationProof{}, errors.Join(err, p.root.RemoveAll(directory))
	}
	id, err := documentFileID(p.root, document)
	if err != nil {
		return publicationProof{}, errors.Join(err, p.root.RemoveAll(directory))
	}
	if id == "" {
		return publicationProof{}, skills.ErrPublicationUnconfirmed
	}
	return publicationProof{FileID: id, Revision: digestDocument(content, true)}, nil
}

// The staged file identifies this publication even if a later edit has changed
// its bytes. A same-content replacement cannot prove the move.
func (p publication) placed(proof publicationProof) (bool, error) {
	for _, document := range []string{p.activeDocument(), filepath.Join(p.store.archiveDir(p.proposal.Name), skillspec.SkillFile)} {
		id, err := documentFileID(p.root, document)
		if err != nil {
			return false, err
		}
		if id == proof.FileID {
			return true, nil
		}
	}
	return false, nil
}

func (p publication) place(ctx context.Context, proof publicationProof) error {
	if err := p.verifyStage(ctx, proof); err != nil {
		return err
	}
	if _, err := p.preimage(ctx); err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	source, destination := p.stagedDirectory(), p.proposal.Name
	if p.proposal.Revises() {
		source, destination = filepath.Join(source, skillspec.SkillFile), p.activeDocument()
	}
	if err := p.root.Rename(source, destination); err != nil {
		return fmt.Errorf("skill publication: place %q: %w", p.proposal.Name, err)
	}
	return nil
}

func (p publication) verifyStage(ctx context.Context, proof publicationProof) error {
	directory := p.stagedDirectory()
	id, err := documentFileID(p.root, filepath.Join(directory, skillspec.SkillFile))
	if err != nil {
		return err
	}
	if id != proof.FileID {
		return skills.ErrPublicationUnconfirmed
	}
	content, found, err := readSkill(ctx, p.root, directory)
	if err != nil {
		return err
	}
	if digestDocument(content, found) != proof.Revision {
		return skills.ErrPublicationUnconfirmed
	}
	return nil
}
