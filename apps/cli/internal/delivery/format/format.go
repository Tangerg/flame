package format

import (
	"cmp"
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/Tangerg/flame/apps/cli/internal/domain/conversation"
	"github.com/Tangerg/flame/sdk/go/protocol"
	"github.com/Tangerg/flame/sdk/go/question"
)

// Separator joins inline metadata wherever the CLI presents it.
const Separator = " · "

const ContinueHeld = "Continue this session?"

// Answer is empty for a question that was left unanswered.
func Answer(value question.Value) string { return strings.Join(value.Words(), ", ") }

// Unresolved names the actions to check before a held Session goes on.
func Unresolved(actions []protocol.Effect) string {
	var text strings.Builder
	if len(actions) == 1 {
		text.WriteString("This action may have taken effect. Check it before you continue.")
	} else {
		text.WriteString("These actions may have taken effect. Check them before you continue.")
	}
	for _, action := range actions {
		name := cmp.Or(action.Title, conversation.ToolLabel(action.Tool))
		if action.Target != name {
			name += Separator + action.Target
		}
		text.WriteString("\n" + strings.Join(strings.Fields(name), " "))
	}
	return text.String()
}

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

// Ago says how long ago something was.
func Ago(at time.Time) string {
	if at.IsZero() {
		return "-"
	}
	amount, unit, recent := Elapsed(time.Since(at))
	if recent {
		return "just now"
	}
	return strconv.Itoa(amount) + unit + " ago"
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

func currencyPrefix(currency string) string {
	if currency == "USD" {
		return "$"
	}
	return currency + " "
}

// Rate keeps the exact amount a price list publishes.
func Rate(currency, amount string) string {
	if _, cents, found := strings.Cut(amount, "."); found && len(cents) == 1 {
		amount += "0"
	}
	return currencyPrefix(currency) + amount
}

// Amount is the exact recorded cost, for readers that account for spending.
func Amount(cost protocol.Money) string { return cost.Currency + " " + cost.Amount }

// Cost rounds to cents, or to two significant digits below ten cents, so a
// status line does not carry a model call's full billing precision.
func Cost(cost protocol.Money) string {
	const cents, significant = 2, 2
	value, err := strconv.ParseFloat(cost.Amount, 64)
	if err != nil {
		return Amount(cost)
	}
	decimals := cents
	if size := math.Abs(value); size > 0 {
		decimals = max(cents, significant-1-int(math.Floor(math.Log10(size))))
	}
	return currencyPrefix(cost.Currency) + strconv.FormatFloat(value, 'f', decimals, 64)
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
		parts = append(parts, Amount(*cost))
	}
	return strings.Join(parts, "  ")
}

func Usage(usage conversation.Usage) string {
	if usage.Empty() {
		return ""
	}
	var parts []string
	if usage.Tokens.Completeness != protocol.UsageUnknown {
		parts = append(parts, Tokens(usage.Tokens))
	}
	if usage.Steps > 0 {
		parts = append(parts, "steps "+strconv.Itoa(usage.Steps))
	}
	if usage.Duration > 0 {
		parts = append(parts, Duration(usage.Duration))
	}
	return strings.Join(parts, "  ")
}

// ApprovalReasons words the causes the Runtime publishes as codes.
func ApprovalReasons(reasons []string) string {
	labels := make([]string, 0, len(reasons))
	for _, reason := range reasons {
		switch reason {
		case "hook":
			reason = "a hook asked for review"
		case "workspaceCommand":
			reason = "runs in the workspace"
		case "workspaceWrite":
			reason = "writes to the workspace"
		case "networkAccess":
			reason = "uses the network"
		case "externalTool":
			reason = "external tool"
		case "outsideWorkspace":
			reason = "reaches outside the workspace"
		case "unknownMutation":
			reason = "unknown effects"
		case "catastrophicCommand":
			reason = "likely to cause serious damage"
		case "scriptTools":
			reason = "can call other tools"
		}
		labels = append(labels, reason)
	}
	return strings.Join(labels, ", ")
}
