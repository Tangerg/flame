package modelcall

import (
	"errors"
	"math"

	"github.com/Tangerg/scope/core/chat"
	"github.com/samber/lo"
)

// A Budget is a snapshot of the calls charged to one limit. It reserves no
// calls. An unlimited scope has no remaining count.
type Budget struct {
	Limit int64
	Used  int64
}

func (b Budget) Remaining() (int64, bool) {
	if b.Limit == 0 {
		return 0, false
	}
	return max(0, b.Limit-b.Used), true
}

func (b Budget) Exhausted() bool {
	remaining, limited := b.Remaining()
	return limited && remaining == 0
}

// Summary adds up a set of calls. Its tokens and cost cover only the calls that
// Reported and Priced count.
type Summary struct {
	Calls     int64
	Completed int64
	Failed    int64
	Unknown   int64
	Reported  int64
	Priced    int64
	Tokens    Tokens
	Cost      Cost
}

func (s Summary) Add(call Result) (Summary, error) {
	if err := call.Validate(); err != nil {
		return Summary{}, err
	}
	s.Calls++
	switch call.State {
	case Completed:
		s.Completed++
	case Failed:
		s.Failed++
	case Unknown:
		s.Unknown++
	}
	if call.Usage == nil {
		return s, nil
	}
	s.Reported++
	var err error
	if s.Tokens, err = s.Tokens.add(*call.Usage); err != nil {
		return Summary{}, err
	}
	if _, priced := call.Cost.NanoUSD(); priced {
		s.Priced++
		if s.Cost, err = s.Cost.add(call.Cost); err != nil {
			return Summary{}, err
		}
	}
	return s, nil
}

func (s Summary) Settled() bool { return s.Completed+s.Failed+s.Unknown == s.Calls }

func (s Summary) Validate() error {
	remaining := s.Calls
	for _, ended := range []int64{s.Completed, s.Failed, s.Unknown} {
		if ended < 0 || ended > remaining {
			return errors.New("modelcall: calls that ended exceed the calls that were made")
		}
		remaining -= ended
	}
	if s.Reported < 0 || s.Reported > s.Completed+s.Failed || s.Priced < 0 || s.Priced > s.Reported {
		return errors.New("modelcall: usage covers calls that did not report it")
	}
	if s.Reported == 0 && s.Tokens != (Tokens{}) {
		return errors.New("modelcall: tokens have no call that reported them")
	}
	if _, priced := s.Cost.NanoUSD(); priced != (s.Priced > 0) {
		return errors.New("modelcall: cost differs from the calls that have a price")
	}
	return s.Tokens.Validate()
}

// Tokens counts what several models reported. A count that one of them never
// reports adds nothing.
type Tokens struct {
	Input      int64
	Output     int64
	Reasoning  int64
	CacheRead  int64
	CacheWrite int64
}

func (t Tokens) Validate() error {
	return chat.Usage{
		InputTokens: t.Input, OutputTokens: t.Output, ReasoningTokens: &t.Reasoning,
		CacheReadInputTokens: &t.CacheRead, CacheWriteInputTokens: &t.CacheWrite,
	}.Validate()
}

func (t Tokens) add(usage chat.Usage) (Tokens, error) {
	for _, count := range []struct {
		total *int64
		value int64
	}{
		{&t.Input, usage.InputTokens},
		{&t.Output, usage.OutputTokens},
		{&t.Reasoning, lo.FromPtr(usage.ReasoningTokens)},
		{&t.CacheRead, lo.FromPtr(usage.CacheReadInputTokens)},
		{&t.CacheWrite, lo.FromPtr(usage.CacheWriteInputTokens)},
	} {
		if count.value > math.MaxInt64-*count.total {
			return Tokens{}, errors.New("modelcall: token count overflows")
		}
		*count.total += count.value
	}
	return t, nil
}

// Cost is an estimate from the provider's list prices. Its zero value means that
// no price is known, not that the call was free.
type Cost struct {
	nanoUSD int64
	known   bool
}

const nanoPerUSD = 1e9

func NewCost(usd float64) (Cost, error) {
	if usd < 0 || math.IsNaN(usd) || math.IsInf(usd, 0) {
		return Cost{}, errors.New("modelcall: cost must be finite and non-negative")
	}
	nano := math.Round(usd * nanoPerUSD)
	if nano >= math.MaxInt64 {
		return Cost{}, errors.New("modelcall: cost overflows")
	}
	return Cost{nanoUSD: int64(nano), known: true}, nil
}

func RestoreCost(nanoUSD *int64) (Cost, error) {
	if nanoUSD == nil {
		return Cost{}, nil
	}
	if *nanoUSD < 0 {
		return Cost{}, errors.New("modelcall: cost must be non-negative")
	}
	return Cost{nanoUSD: *nanoUSD, known: true}, nil
}

func (c Cost) NanoUSD() (int64, bool) { return c.nanoUSD, c.known }

func (c Cost) OptionalNanoUSD() *int64 {
	if !c.known {
		return nil
	}
	return &c.nanoUSD
}

func (c Cost) OptionalUSD() *float64 {
	if !c.known {
		return nil
	}
	return new(float64(c.nanoUSD) / nanoPerUSD)
}

func (c Cost) add(price Cost) (Cost, error) {
	if price.nanoUSD > math.MaxInt64-c.nanoUSD {
		return Cost{}, errors.New("modelcall: cost overflows")
	}
	return Cost{nanoUSD: c.nanoUSD + price.nanoUSD, known: true}, nil
}
