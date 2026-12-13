package main

import (
	"fmt"
	"io"
	"log"
	"os"
	"time"

	"github.com/Waterkyuu/soroi"
)

// scoreboard prints one featured score alongside measurements for the entire audience.
type scoreboard struct {
	// out writes the same results to a terminal or a pipe.
	out *log.Logger
	// match supplies the featured viewer's current score, including during an outage.
	match *soroi.QueryHandle[score]
	// terminal enables paced output independently of query execution.
	terminal bool
	// previous tracks bulk calls already attributed to earlier events.
	previous int32
}

// newScoreboard keeps redirected output free of terminal controls and delays.
func newScoreboard(out io.Writer, match *soroi.QueryHandle[score]) *scoreboard {
	b := &scoreboard{out: log.New(out, "", 0), match: match}
	if file, ok := out.(*os.File); ok {
		info, err := file.Stat()
		b.terminal = err == nil && info.Mode()&os.ModeCharDevice != 0 && os.Getenv("TERM") != "dumb"
	}
	return b
}

// line highlights one event and leaves earlier measurements visible for comparison.
func (b *scoreboard) line(color, text string) {
	if b.terminal {
		time.Sleep(550 * time.Millisecond)
		if os.Getenv("NO_COLOR") == "" {
			text = "\033[1;" + color + "m" + text + "\033[0m"
		}
	}
	b.out.Print(text)
}

// open separates same-key request sharing from batching across different keys.
func (b *scoreboard) open(stats soroi.Stats, calls int32) {
	b.out.Print("\n  soroi   /   MATCHDAY                                  LOCAL REPLAY")
	b.out.Print("  ------------------------------------------------------------------")
	b.line("96", fmt.Sprintf(
		"  %s viewers      |  Query     %s merged into active loads",
		count(viewers),
		count(stats.MergedRequests),
	))
	b.line("96", fmt.Sprintf("     %d match keys   |  Batcher   distinct keys grouped together", stats.Loads))
	b.line("92", fmt.Sprintf("       %s    |  Updates   all viewers have scores", formatCount(int(calls), "bulk call")))
	b.out.Printf("\n  MATCH #%d   /   North vs South                            FEED CALLS", featured)
	b.out.Print("  ------------------------------------------------------------------")
	b.previous = calls
}

// event attributes only new feed calls to the action on this row.
func (b *scoreboard) event(color, text string, calls int32) {
	b.line(color, fmt.Sprintf("  %-60s  +%d", text, calls-b.previous))
	b.previous = calls
}

// reload shows the number of fresh Fetch decisions reported by the client.
func (b *scoreboard) reload(stats soroi.Stats, calls int32) {
	result := b.match.Snapshot().Data.Result
	b.event("96", fmt.Sprintf("88'    RELOAD    %s   %s cache hits", result, count(stats.CacheHits)), calls)
}

// offline reports how many viewers retained data despite the failed refresh.
func (b *scoreboard) offline(retained int, calls int32) {
	result := b.match.Snapshot().Data.Result
	b.event("93", fmt.Sprintf("89'    OFFLINE   %s   %s still show the last score", result, count(retained)), calls)
}

// live records the successful refresh after the feed recovers.
func (b *scoreboard) live(restored int, calls int32) {
	result := b.match.Snapshot().Data.Result
	b.event("92", fmt.Sprintf("90'    LIVE      %s   %s live again", result, count(restored)), calls)
}

// goal shows the actual fan-out of one push and the cost of the whole replay.
func (b *scoreboard) goal(before score, updated int, calls int32) {
	b.event("92", fmt.Sprintf(
		"90+4'  GOAL      %s -> %s   %s updated / %s untouched",
		before.Result,
		b.match.Snapshot().Data.Result,
		count(updated),
		count(viewers-updated),
	), calls)
	b.out.Print("  ------------------------------------------------------------------")
	b.out.Printf("  FULL TIME   %s viewers   /   %d feed calls including the outage\n\n", count(viewers), calls)
}

// count groups decimal digits to keep audience sizes easy to scan.
func count[N int | uint64](n N) string {
	s := fmt.Sprint(n)
	for i := len(s) - 3; i > 0; i -= 3 {
		s = s[:i] + "," + s[i:]
	}
	return s
}
