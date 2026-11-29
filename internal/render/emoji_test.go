package render

import (
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/fredrikaverpil/claudeline/internal/stdin"
	"github.com/fredrikaverpil/claudeline/internal/usage"
)

var ansiRE = regexp.MustCompile("\x1b\\[[0-9;]*m|\x1b\\]8;;[^\a]*\a")

// plain strips ANSI and OSC 8 sequences and turns NBSP back into spaces.
func plain(s string) string {
	return strings.ReplaceAll(ansiRE.ReplaceAllString(s, ""), " ", " ")
}

func f64(v float64) *float64 { return &v }

// rateLimits builds stdin rate limits; a nil pct leaves that window out.
func rateLimits(five, seven *float64) *struct {
	FiveHour *stdin.RateLimit `json:"five_hour"`
	SevenDay *stdin.RateLimit `json:"seven_day"`
} {
	rl := &struct {
		FiveHour *stdin.RateLimit `json:"five_hour"`
		SevenDay *stdin.RateLimit `json:"seven_day"`
	}{}
	if five != nil {
		rl.FiveHour = &stdin.RateLimit{UsedPercentage: five}
	}
	if seven != nil {
		rl.SevenDay = &stdin.RateLimit{UsedPercentage: seven}
	}
	return rl
}

func TestEmojiThreshold(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		raw  string
		want int
	}{
		{name: "unset uses default", raw: "", want: 50},
		{name: "override", raw: "70", want: 70},
		{name: "whitespace trimmed", raw: " 30 ", want: 30},
		{name: "zero is valid", raw: "0", want: 0},
		{name: "not a number uses default", raw: "high", want: 50},
		{name: "float uses default", raw: "50.5", want: 50},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			if got := emojiThreshold(tt.raw); got != tt.want {
				t.Errorf("emojiThreshold(%q) = %d, want %d", tt.raw, got, tt.want)
			}
		})
	}
}

func TestGaugeEmojiFor(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name      string
		g         gauge
		pct       int
		threshold int
		want      string
	}{
		{name: "context 50 at threshold", g: gaugeContext, pct: 50, threshold: 50, want: "🧠"},
		{name: "context 51 above", g: gaugeContext, pct: 51, threshold: 50, want: "🫠"},
		{name: "5h 50 at threshold", g: gaugeFiveHour, pct: 50, threshold: 50, want: "🔋"},
		{name: "5h 51 above", g: gaugeFiveHour, pct: 51, threshold: 50, want: "🪫"},
		{name: "7d 50 at threshold", g: gaugeSevenDay, pct: 50, threshold: 50, want: "📅"},
		{name: "7d 51 above", g: gaugeSevenDay, pct: 51, threshold: 50, want: "🚨"},
		{name: "custom threshold keeps low", g: gaugeFiveHour, pct: 60, threshold: 70, want: "🔋"},
		{name: "over 100 clamped", g: gaugeContext, pct: 120, threshold: 100, want: "🧠"},
		{name: "negative clamped", g: gaugeSevenDay, pct: -5, threshold: 0, want: "📅"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			if got := gaugeEmojiFor(tt.g, tt.pct, tt.threshold); got != tt.want {
				t.Errorf("gaugeEmojiFor(%d, %d, %d) = %q, want %q", tt.g, tt.pct, tt.threshold, got, tt.want)
			}
		})
	}
}

func TestContextEmoji(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name           string
		pct            int
		threshold      int
		nearCompaction bool
		want           string
	}{
		{name: "near compaction above threshold", pct: 85, threshold: 50, nearCompaction: true, want: "🤯"},
		{name: "near compaction below threshold", pct: 30, threshold: 50, nearCompaction: true, want: "🤯"},
		{name: "high", pct: 79, threshold: 50, want: "🫠"},
		{name: "low", pct: 40, threshold: 50, want: "🧠"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			if got := contextEmoji(tt.pct, tt.threshold, tt.nearCompaction); got != tt.want {
				t.Errorf("contextEmoji(%d, %d, %v) = %q, want %q",
					tt.pct, tt.threshold, tt.nearCompaction, got, tt.want)
			}
		})
	}
}

func TestContextAlerts(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name        string
		exceeds200k bool
		cache       string
		want        string
	}{
		{name: "none", want: ""},
		{name: "extended context", exceeds200k: true, want: "🥵"},
		{name: "cache miss", cache: "🥊", want: "🥊"},
		{name: "cache countdown", cache: "🥊12m", want: "🥊12m"},
		{name: "both in order", exceeds200k: true, cache: "🥊3m", want: "🥵 🥊3m"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			if got := contextAlerts(tt.exceeds200k, tt.cache); got != tt.want {
				t.Errorf("contextAlerts(%v, %q) = %q, want %q", tt.exceeds200k, tt.cache, got, tt.want)
			}
		})
	}
}

func TestDecorateGauges(t *testing.T) {
	t.Parallel()

	sep := Dim + " │ " + Reset
	tests := []struct {
		name                  string
		in                    gaugeInput
		ctx, usage5h, usage7d string
		want5h, want7d        string
		wantCtx               string
	}{
		{
			name:    "countdown moved whole into alerts segment",
			in:      gaugeInput{threshold: 50, contextPct: 25, cacheIndicator: "🥊10m", pct5: -1, pct7: -1},
			ctx:     "ctx",
			wantCtx: "🥊10m" + sep + "🧠 ctx",
		},
		{
			name:    "no alerts no segment",
			in:      gaugeInput{threshold: 50, contextPct: 25, pct5: 10, pct7: 60},
			ctx:     "ctx",
			usage5h: "5h",
			usage7d: "7d",
			wantCtx: "🧠 ctx",
			want5h:  "🔋 5h",
			want7d:  "🚨 7d",
		},
		{
			name:    "absent bars stay empty",
			in:      gaugeInput{threshold: 50, contextPct: 90, nearCompaction: true, pct5: -1, pct7: -1},
			ctx:     "ctx",
			usage7d: "sub-bars only",
			wantCtx: "🤯 ctx",
			want7d:  "sub-bars only",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			ctx, five, seven := decorateGauges(tt.in, tt.ctx, tt.usage5h, tt.usage7d)
			if ctx != tt.wantCtx || five != tt.want5h || seven != tt.want7d {
				t.Errorf("decorateGauges() = (%q, %q, %q), want (%q, %q, %q)",
					ctx, five, seven, tt.wantCtx, tt.want5h, tt.want7d)
			}
		})
	}
}

func TestBuild_Emoji(t *testing.T) {
	t.Parallel()

	inTen := time.Now().Add(10 * time.Minute).Unix()
	countdown := &stdin.PromptCache{TTL: "1h", ExpiresAt: &inTen}

	tests := []struct {
		name    string
		p       Params
		want    string   // exact plain output, when set
		contain []string // substrings that must appear
		absent  []string // substrings that must not appear
	}{
		{
			name:   "no alerts no alerts segment",
			p:      Params{ContextUsedPct: f64(25)},
			want:   "Pro │ Opus │ 🧠 █░░░░ 25%",
			absent: []string{"🥵", "🥊"},
		},
		{
			name: "threshold 50 stays low",
			p:    Params{ContextUsedPct: f64(50), StdinRateLimits: rateLimits(f64(50), f64(50))},
			want: "Pro │ Opus │ 🧠 ██░░░ 50% │ 🔋 ██░░░ 50% │ 📅 ██░░░ 50%",
		},
		{
			name: "threshold 51 goes high",
			p:    Params{ContextUsedPct: f64(51), StdinRateLimits: rateLimits(f64(51), f64(51))},
			want: "Pro │ Opus │ 🫠 ██░░░ 51% │ 🪫 ██░░░ 51% │ 🚨 ██░░░ 51%",
		},
		{
			name: "env override raises threshold",
			p: Params{
				ContextUsedPct: f64(60), StdinRateLimits: rateLimits(f64(60), f64(71)), EmojiThreshold: "70",
			},
			want: "Pro │ Opus │ 🧠 ███░░ 60% │ 🔋 ███░░ 60% │ 🚨 ███░░ 71%",
		},
		{
			name:    "invalid override uses default",
			p:       Params{ContextUsedPct: f64(10), StdinRateLimits: rateLimits(f64(51), nil), EmojiThreshold: "x"},
			contain: []string{"🪫 ██░░░ 51%"},
		},
		{
			name:   "near compaction swaps warning for 🤯",
			p:      Params{ContextUsedPct: f64(85)},
			want:   "Pro │ Opus │ 🤯 ████░ 85%",
			absent: []string{"⚠️"},
		},
		{
			name:    "custom compaction below threshold still 🤯",
			p:       Params{ContextUsedPct: f64(45), CompactPctOverride: "40"},
			contain: []string{"🤯 ██░░░ 45%"},
			absent:  []string{"⚠️"},
		},
		{
			name: "extended context alert",
			p:    Params{ContextUsedPct: f64(30), Exceeds200kTokens: true},
			want: "Pro │ Opus │ 🥵 │ 🧠 █░░░░ 30%",
		},
		{
			name: "cache miss alert",
			p:    Params{ContextUsedPct: f64(30), CacheMiss: true},
			want: "Pro │ Opus │ 🥊 │ 🧠 █░░░░ 30%",
		},
		{
			name:   "cache countdown moved whole",
			p:      Params{ContextUsedPct: f64(25), PromptCache: countdown},
			want:   "Pro │ Opus │ 🥊10m │ 🧠 █░░░░ 25%",
			absent: []string{"25% 10m"},
		},
		{
			name: "both alerts in order",
			p:    Params{ContextUsedPct: f64(25), Exceeds200kTokens: true, PromptCache: countdown},
			want: "Pro │ Opus │ 🥵 🥊10m │ 🧠 █░░░░ 25%",
		},
		{
			name:   "5h and 7d absent",
			p:      Params{ContextUsedPct: f64(25)},
			absent: []string{"🔋", "🪫", "📅", "🚨"},
		},
		{
			name:   "5h absent 7d keeps calendar",
			p:      Params{ContextUsedPct: f64(25), StdinRateLimits: rateLimits(nil, f64(60))},
			want:   "Pro │ Opus │ 🧠 █░░░░ 25% │ 🚨 ███░░ 60%",
			absent: []string{"🔋", "🪫"},
		},
		{
			name: "7d with only sub-bars gets no emoji",
			p: Params{ContextUsedPct: f64(25), Usage: &usage.Response{
				FiveHour:       &usage.QuotaLimit{Utilization: 10},
				SevenDaySonnet: &usage.QuotaLimit{Utilization: 70},
			}},
			contain: []string{"🔋 ░░░░░ 10%"},
			absent:  []string{"📅", "🚨"},
		},
		{
			name: "usage API fallback",
			p: Params{ContextUsedPct: f64(25), Usage: &usage.Response{
				FiveHour: &usage.QuotaLimit{Utilization: 51},
				SevenDay: &usage.QuotaLimit{Utilization: 20},
			}},
			want: "Pro │ Opus │ 🧠 █░░░░ 25% │ 🪫 ██░░░ 51% │ 📅 █░░░░ 20%",
		},
		{
			name: "7d emoji leads its sub-bars",
			p: Params{
				ContextUsedPct:  f64(25),
				StdinRateLimits: rateLimits(nil, f64(20)),
				Usage:           &usage.Response{SevenDayOpus: &usage.QuotaLimit{Utilization: 90}},
			},
			want: "Pro │ Opus │ 🧠 █░░░░ 25% │ 📅 █░░░░ 20% · ████░ 90% opus",
		},
		{
			name: "context unavailable",
			p:    Params{},
			want: "Pro │ Opus │ 🧠 ░░░░░ 0%",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			p := tt.p
			p.LoginType, p.Model = "Pro", "Opus"
			got := plain(Build(p))
			if tt.want != "" && got != tt.want {
				t.Errorf("Build() = %q, want %q", got, tt.want)
			}
			for _, s := range tt.contain {
				if !strings.Contains(got, s) {
					t.Errorf("Build() = %q, want it to contain %q", got, s)
				}
			}
			for _, s := range tt.absent {
				if strings.Contains(got, s) {
					t.Errorf("Build() = %q, want it not to contain %q", got, s)
				}
			}
		})
	}
}
