package render

import (
	"strconv"
	"strings"
)

// This file holds fork-only customizations: emoji prefixes on the usage
// gauges and a separate context alerts segment. Keep fork logic here so
// render.go stays close to upstream.

// DefaultEmojiThreshold is the usage percentage above which gauges switch to
// their "high" emoji. Override with CLAUDELINE_EMOJI_THRESHOLD.
const DefaultEmojiThreshold = 50

// contextFullEmoji replaces the context emoji near compaction, in place of
// upstream's " ⚠️" suffix.
const contextFullEmoji = "🤯"

// gauge identifies a usage bar, so emoji follow the bar kind rather than its
// position in the line.
type gauge int

const (
	gaugeContext gauge = iota
	gaugeFiveHour
	gaugeSevenDay
)

// gaugeEmoji holds the low (<= threshold) and high (> threshold) emoji per gauge.
var gaugeEmoji = [...]struct{ low, high string }{
	gaugeContext:  {low: "🧠", high: "🫠"},
	gaugeFiveHour: {low: "🔋", high: "🪫"},
	gaugeSevenDay: {low: "📅", high: "🚨"},
}

// emojiThreshold parses the raw CLAUDELINE_EMOJI_THRESHOLD value, falling back
// to DefaultEmojiThreshold when it is empty or not an integer.
func emojiThreshold(raw string) int {
	n, err := strconv.Atoi(strings.TrimSpace(raw))
	if err != nil {
		return DefaultEmojiThreshold
	}
	return n
}

// gaugeEmojiFor returns the emoji for g at pct, clamped to 0–100 as the bar shows it.
func gaugeEmojiFor(g gauge, pct, threshold int) string {
	if max(0, min(100, pct)) > threshold {
		return gaugeEmoji[g].high
	}
	return gaugeEmoji[g].low
}

// contextEmoji returns 🤯 near compaction, otherwise the context gauge emoji.
func contextEmoji(pct, threshold int, nearCompaction bool) string {
	if nearCompaction {
		return contextFullEmoji
	}
	return gaugeEmojiFor(gaugeContext, pct, threshold)
}

// contextAlerts joins the context alerts: 🥵 for extended context, then the
// prompt cache indicator (🥊 or 🥊<n>m) verbatim. Returns "" when none fire.
func contextAlerts(exceeds200k bool, cacheIndicator string) string {
	alerts := make([]string, 0, 2)
	if exceeds200k {
		alerts = append(alerts, "🥵")
	}
	if cacheIndicator != "" {
		alerts = append(alerts, cacheIndicator)
	}
	return strings.Join(alerts, " ")
}

// gaugeInput is the structured data the emoji decoration needs from Build.
type gaugeInput struct {
	threshold      int
	contextPct     int
	nearCompaction bool
	exceeds200k    bool
	cacheIndicator string // CacheIndicator output, moved as a whole.
	pct5, pct7     int    // -1 when the aggregate bar is absent.
}

// decorateGauges prefixes the context, 5h and 7d bars with emoji and puts the
// context alerts in their own segment in front of the context bar.
func decorateGauges(in gaugeInput, contextBar, usage5h, usage7d string) (ctx, fiveHour, sevenDay string) {
	ctx = contextEmoji(in.contextPct, in.threshold, in.nearCompaction) + " " + contextBar
	if alerts := contextAlerts(in.exceeds200k, in.cacheIndicator); alerts != "" {
		ctx = alerts + Dim + " │ " + Reset + ctx
	}
	fiveHour, sevenDay = usage5h, usage7d
	if in.pct5 >= 0 && usage5h != "" {
		fiveHour = gaugeEmojiFor(gaugeFiveHour, in.pct5, in.threshold) + " " + usage5h
	}
	if in.pct7 >= 0 && usage7d != "" {
		sevenDay = gaugeEmojiFor(gaugeSevenDay, in.pct7, in.threshold) + " " + usage7d
	}
	return ctx, fiveHour, sevenDay
}
