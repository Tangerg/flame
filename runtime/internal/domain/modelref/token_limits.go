package modelref

import (
	"cmp"
	"errors"
	"fmt"
)

// TokenLimits retains the published units: zero means unknown.
type TokenLimits struct {
	window, input, output int64
}

func NewTokenLimits(window, input, output int64) (TokenLimits, error) {
	if window < 0 || input < 0 || output < 0 {
		return TokenLimits{}, errors.New("model token limits: negative capacity")
	}
	if window > 0 && input > window {
		return TokenLimits{}, fmt.Errorf("model token limits: max input %d exceeds context window %d", input, window)
	}
	return TokenLimits{window: window, input: input, output: output}, nil
}

func (t TokenLimits) Window() int64 { return t.window }

// InputCeiling reports zero only when neither an input limit nor a window is known.
// Some streaming models publish a larger output than their context window. Their
// window limits input alone, so reserving output does not reduce it.
func (t TokenLimits) InputCeiling(maxOutput *int64) (int64, error) {
	ceiling := cmp.Or(t.input, t.window)
	if maxOutput == nil {
		return ceiling, nil
	}
	reserved := *maxOutput
	if reserved <= 0 {
		return 0, errors.New("model token limits: output reservation must be positive")
	}
	if t.output > 0 && reserved > t.output {
		return 0, fmt.Errorf("model token limits: requested output %d exceeds maximum %d", reserved, t.output)
	}
	if t.window > 0 && t.output <= t.window {
		if reserved >= t.window {
			return 0, fmt.Errorf("model token limits: reserved output %d exhausts context window %d", reserved, t.window)
		}
		ceiling = min(ceiling, t.window-reserved)
	}
	return ceiling, nil
}

// ErrInputTooLarge is determined before dispatch. A utility request can still
// be partitioned without repeating a generation.
var ErrInputTooLarge = errors.New("input exceeds the model's capacity")

type InputBudget struct {
	ceiling int64
	trigger int64
}

// The threshold starts work on a shorter conversation. Only a published
// input ceiling can rule out a request, including a protected first message.
func (t TokenLimits) Budget(maxOutput *int64) (InputBudget, error) {
	ceiling, err := t.InputCeiling(maxOutput)
	if err != nil {
		return InputBudget{}, err
	}
	const triggerPercent = 80
	trigger := int64(100_000)
	if t.window > 0 {
		trigger = max(1, t.window/100*triggerPercent+t.window%100*triggerPercent/100)
	}
	if ceiling > 0 {
		trigger = min(trigger, ceiling)
	}
	return InputBudget{ceiling: ceiling, trigger: trigger}, nil
}

func (b InputBudget) Bounded() bool { return b.ceiling > 0 }

func (b InputBudget) NeedsCompaction(tokens int64) bool { return tokens >= b.trigger }

func (b InputBudget) CompactsAt() int64 { return b.trigger }

func (b InputBudget) Admit(tokens int64) error {
	if b.ceiling > 0 && tokens > b.ceiling {
		return fmt.Errorf("%w: %d tokens for a limit of %d", ErrInputTooLarge, tokens, b.ceiling)
	}
	return nil
}
