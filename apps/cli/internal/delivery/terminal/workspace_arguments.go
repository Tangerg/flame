package terminal

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/Tangerg/flame/apps/cli/internal/domain/workspace"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

const (
	optionPrefix     = "--"
	optionTerminator = "--"
	baseOption       = "--base"
	rawOption        = "--raw"
	limitOption      = "--limit"
	pathOption       = "--path"
	recursiveOption  = "--recursive"
	ignoredOption    = "--ignored"
	globOption       = "--glob"
)

type commandOptionCursor struct {
	remaining string
	seen      map[string]struct{}
	stopped   bool
}

func newCommandOptionCursor(argument string) *commandOptionCursor {
	return &commandOptionCursor{remaining: strings.TrimSpace(argument), seen: make(map[string]struct{})}
}

func (c *commandOptionCursor) Next() (string, bool, error) {
	if c.stopped || c.remaining == "" {
		return "", false, nil
	}
	token, rest := nextCommandToken(c.remaining)
	if token == optionTerminator {
		c.remaining, c.stopped = strings.TrimSpace(rest), true
		return "", false, nil
	}
	if !strings.HasPrefix(token, optionPrefix) {
		return "", false, nil
	}
	c.remaining = strings.TrimSpace(rest)
	if _, duplicate := c.seen[token]; duplicate {
		return "", false, fmt.Errorf("option %s was specified more than once", token)
	}
	c.seen[token] = struct{}{}
	return token, true, nil
}

func (c *commandOptionCursor) Value(option string) (string, error) {
	value, rest := nextCommandToken(c.remaining)
	if value == "" || strings.HasPrefix(value, optionPrefix) {
		return "", fmt.Errorf("option %s requires a value", option)
	}
	c.remaining = strings.TrimSpace(rest)
	return value, nil
}

func (c *commandOptionCursor) PositiveInt(option string) (int, error) {
	value, err := c.Value(option)
	if err != nil {
		return 0, err
	}
	parsed, err := strconv.Atoi(value)
	if err != nil || parsed <= 0 {
		return 0, fmt.Errorf("option %s requires a positive integer", option)
	}
	return parsed, nil
}

func (c *commandOptionCursor) Rest() string { return strings.TrimSpace(c.remaining) }

func nextCommandToken(value string) (token, rest string) {
	value = strings.TrimSpace(value)
	if value == "" {
		return "", ""
	}
	if boundary := strings.IndexAny(value, " \t\r\n"); boundary >= 0 {
		return value[:boundary], value[boundary:]
	}
	return value, ""
}

type workspaceDiffSelection struct {
	path   string
	mode   protocol.ComparisonMode
	format protocol.DiffFormat
	limit  workspace.DiffRowLimit
}

func parseWorkspaceDiffSelection(argument string) (workspaceDiffSelection, error) {
	selection := workspaceDiffSelection{
		mode: protocol.CompareAll, format: protocol.DiffFormatRows, limit: workspace.DefaultDiffRowLimit(),
	}
	cursor := newCommandOptionCursor(argument)
	for {
		option, ok, err := cursor.Next()
		if err != nil {
			return workspaceDiffSelection{}, err
		}
		if !ok {
			break
		}
		switch option {
		case baseOption:
			selection.mode = protocol.CompareBase
		case rawOption:
			selection.format = protocol.DiffFormatUnified
		case limitOption:
			rows, parseErr := cursor.PositiveInt(option)
			if parseErr != nil {
				return workspaceDiffSelection{}, parseErr
			}
			selection.limit, err = workspace.NewDiffRowLimit(rows)
			if err != nil {
				return workspaceDiffSelection{}, err
			}
		default:
			return workspaceDiffSelection{}, errCommandUsage
		}
	}
	selection.path = cursor.Rest()
	if selection.limit.Rows() > 0 && selection.format == protocol.DiffFormatUnified {
		return workspaceDiffSelection{}, fmt.Errorf("%s counts rows and cannot limit a %s patch", limitOption, rawOption)
	}
	return selection, nil
}

func parseSearchRequest(root, argument string) (workspace.SearchRequest, error) {
	request := workspace.SearchRequest{Workspace: root}
	cursor := newCommandOptionCursor(argument)
	for {
		option, ok, err := cursor.Next()
		if err != nil {
			return workspace.SearchRequest{}, err
		}
		if !ok {
			break
		}
		if option != pathOption {
			return workspace.SearchRequest{}, errCommandUsage
		}
		if request.Path, err = cursor.Value(option); err != nil {
			return workspace.SearchRequest{}, err
		}
	}
	request.Query = cursor.Rest()
	if request.Query == "" {
		return workspace.SearchRequest{}, errCommandUsage
	}
	return request, nil
}

func parseFilesRequest(root, argument string) (workspace.FilesRequest, error) {
	request := workspace.FilesRequest{Workspace: root}
	cursor := newCommandOptionCursor(argument)
	for {
		option, ok, err := cursor.Next()
		if err != nil {
			return workspace.FilesRequest{}, err
		}
		if !ok {
			break
		}
		switch option {
		case recursiveOption:
			request.Recursive = true
		case ignoredOption:
			request.IncludeIgnored = true
		case globOption:
			if request.Glob, err = cursor.Value(option); err != nil {
				return workspace.FilesRequest{}, err
			}
		default:
			return workspace.FilesRequest{}, errCommandUsage
		}
	}
	request.Path = cursor.Rest()
	return request, nil
}
