package format

import (
	"strconv"
	"strings"
	"time"

	"github.com/Tangerg/flame/apps/cli/internal/domain/conversation"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

// Separator joins inline metadata wherever the CLI presents it.
const Separator = " · "

func Duration(d time.Duration) string {
	if d < time.Second {
		return strconv.FormatInt(d.Milliseconds(), 10) + "ms"
	}
	return strconv.FormatFloat(d.Seconds(), 'f', 1, 64) + "s"
}

const (
	thousandsGroupDigits = 3
	day                  = 24 * time.Hour
)

// Under a minute a duration is recent and carries no amount; otherwise it is
// counted in its largest whole unit.
func Elapsed(d time.Duration) (amount int, unit string, recent bool) {
	switch {
	case d < time.Minute:
		return 0, "", true
	case d < time.Hour:
		return int(d / time.Minute), "m", false
	case d < day:
		return int(d / time.Hour), "h", false
	default:
		return int(d / day), "d", false
	}
}

func Thousands(value int64) string {
	return Digits(strconv.FormatInt(value, 10))
}

func Digits(digits string) string {
	if digits == "" {
		return ""
	}
	first := 0
	if digits[0] == '-' {
		first = 1
	}
	for i := len(digits) - thousandsGroupDigits; i > first; i -= thousandsGroupDigits {
		digits = digits[:i] + "," + digits[i:]
	}
	return digits
}

func Tokens(tokens protocol.TokenUsage) string {
	var parts []string
	if tokens.Input != "" {
		parts = append(parts, "↑"+Digits(tokens.Input))
	}
	if tokens.Output != "" {
		parts = append(parts, "↓"+Digits(tokens.Output))
	}
	if tokens.CacheRead != "" {
		parts = append(parts, "cached "+Digits(tokens.CacheRead))
	}
	if tokens.Completeness != protocol.UsageComplete {
		parts = append(parts, string(tokens.Completeness))
	}
	if cost := tokens.Cost; cost != nil {
		parts = append(parts, cost.Currency+" "+cost.Amount)
	}
	return strings.Join(parts, "  ")
}

func Usage(usage conversation.Usage) string {
	if usage.Empty() {
		return ""
	}
	parts := []string{Tokens(usage.Tokens)}
	if usage.Steps > 0 {
		parts = append(parts, "steps "+strconv.Itoa(usage.Steps))
	}
	if usage.Duration > 0 {
		parts = append(parts, Duration(usage.Duration))
	}
	return strings.Join(parts, "  ")
}
