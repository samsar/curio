package ask

import (
	"os"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gopkg.in/yaml.v3"

	"github.com/samsar/curio/internal/config"
)

// autoItem is one search of testdata/auto.yaml.
type autoItem struct {
	ID    int    `yaml:"id"`
	Text  string `yaml:"text"`
	Label string `yaml:"label"`
	Hard  bool   `yaml:"hard"`
	Split string `yaml:"split"`
	Score int    `yaml:"score"`
}

// autoItems reads testdata/auto.yaml.
func autoItems(t *testing.T) []autoItem {
	t.Helper()
	raw, err := os.ReadFile("testdata/auto.yaml")
	require.NoError(t, err)
	var set struct {
		Items []autoItem `yaml:"items"`
	}
	require.NoError(t, yaml.Unmarshal(raw, &set))
	require.NotEmpty(t, set.Items)
	return set.Items
}

// TestAutoScore_Script: AutoScore gives every search of the synthetic set
// the score the measurement's script gave it, and each search carries the
// split its id gives it.
func TestAutoScore_Script(t *testing.T) {
	for _, item := range autoItems(t) {
		assert.Equal(t, item.Score, AutoScore(item.Text), "%d: %q", item.ID, item.Text)
		split := "train"
		if item.ID%10 >= 7 {
			split = "dev"
		}
		assert.Equal(t, split, item.Split, "%d", item.ID)
		assert.Contains(t, []string{"answer", "results"}, item.Label, "%d", item.ID)
	}
}

// The measured rates of R on the synthetic set's dev split at the
// threshold: wrong starts among the 120 searches a page serves, 10.8 per
// 100, and misses among the 117 an answer serves, 5.1 per 100. They are
// ceilings.
const (
	autoDevWrongStarts = 13
	autoDevMisses      = 6
)

// TestAutoScore_Rates: on the synthetic set's dev split, at autoThreshold,
// R starts no more searches a page serves, and misses no more an answer
// serves, than it did as measured.
func TestAutoScore_Rates(t *testing.T) {
	var results, answers, wrong, missed int
	for _, item := range autoItems(t) {
		if item.Split != "dev" {
			continue
		}
		starts := AutoQuestions.Starts(item.Text)
		switch item.Label {
		case "results":
			results++
			if starts {
				wrong++
			}
		case "answer":
			answers++
			if !starts {
				missed++
			}
		}
	}
	require.Equal(t, 120, results)
	require.Equal(t, 117, answers)
	t.Logf("dev: wrong starts %d/%d, misses %d/%d", wrong, results, missed, answers)
	assert.LessOrEqual(t, wrong, autoDevWrongStarts)
	assert.LessOrEqual(t, missed, autoDevMisses)
}

// TestAutoScore_Rules: each rule adds or takes its points, alone and
// together, on searches written for it.
func TestAutoScore_Rules(t *testing.T) {
	for _, tc := range []struct {
		q    string
		want int
	}{
		{"", 0},
		{"kafka consumer group rebalancing", 0},
		{"rebalancing?", 2},                     // a "?"
		{"how does kafka rebalance", 2},         // a question word first
		{"does kafka rebalance", 2},             // an auxiliary first
		{"explain kafka rebalancing", 2},        // an imperative first
		{"please explain kafka rebalancing", 2}, // past a polite opener
		{"remind me how kafka rebalances", 2},   // "remind me" is the imperative
		{"list of kafka settings", 0},           // "list of" is a page's name
		{"list kafka settings", 2},              // "list" asks
		{"give me tips on kafka", 3},            // advice asked, and "tips on"
		{"give me the link to kafka docs", -6},  // a page asked, pointed at and named at the end
		{"kafka rebalancing, what changed", 2},  // a ", what" tail
		{"kafka rebalancing gist", 3},           // a summary noun, which is answer-like too
		{"key lessons from kafka", 2},           // a summary noun alone
		{"kafka vs pulsar for a startup", 1},    // answer-like
		{"vitamin d dose winter", 1},            // answer-like, a word
		{"my kafka consumer keeps lagging", 1},  // the person's own problem
		{"my bookmarks on kafka", 0},            // the person's library, no problem
		{"what was that kafka article", -4},     // a question word, a pointer, a page at the end
		{"that article about kafka", -3},        // pointed at
		{"what did that kafka post say", 2},     // pointed at, but its words asked for
		{"kafka rebalancing video", -3},         // a page at the end
		{"kafka rebalancing video?", -1},        // and a "?"
		{"tldr of the kafka paper", 5},          // an imperative and a summary noun, which spares the page's noun
		{"everything about kafka", 3},
		{"What did I save about Bread baking?", 7},    // the home's example: a question word, "?", the list route
		{"How did my interests change this year?", 8}, // the home's other example, the interests route
		{"how did my interests change", 6},            // a question word, the interests route, "my interests"
		{"does kafka actually lose writes", 5},        // the evidence route and an auxiliary
		{"wie funktioniert kafka", 0},                 // another language: its words read as no cue
		{"¿cómo funciona kafka?", 2},                  // another language: its "?" alone
		{"  HOW does kafka rebalance  ", 2},           // lowercased and trimmed
		{"\u0130s kafka fast", 1},                     // lowercased as Python does, "i" and a dot: the person, no auxiliary
		{"\u0130s kafka actually durable", 4},         // but routed as written, its "is" a claim's (the evidence route)
		{"étips for consumers", 0},                    // a letter outside ASCII is a word's: no boundary before "tips"
		{"é tips for consumers", 1},                   // a boundary
		{"kafka,\u00a0what changed", 2},               // Python's whitespace after the comma
		{"kafka,\u0085what changed", 2},               // NEL is Python's whitespace too
		{"kafka rebalancing video\u0085?", -1},        // and between a page's noun at the end and its "?"
		{"\u0663tips for consumers", 0},               // a digit outside ASCII is a word's, as a letter is
		{"\u0663 tips for consumers", 1},              // a boundary
		{"please", 0},                                 // polite words alone: the last is the first word
		{"ok please", 0},                              // the last never passed over
		{"please remind", 2},                          // even an imperative, "remind" without "me"
		{"\x1cmy kafka consumer keeps lagging", 1},    // Python trims a separator off the start
		{"how to tune kafka", 3},                      // a question word and "how to"
		{"what is the best way to tune kafka", 3},     // a question word and "best way"
		{"which site had the kafka calculator", -4},   // a pointer and a page at the end, after a question word
	} {
		assert.Equal(t, tc.want, AutoScore(tc.q), "%q", tc.q)
	}
}

// TestAuto_Starts: under questions, an answer starts at autoThreshold or
// more, and "" is questions; always starts every search, off none.
func TestAuto_Starts(t *testing.T) {
	question, lookup := "how does kafka rebalance", "kafka rebalancing video"
	require.GreaterOrEqual(t, AutoScore(question), autoThreshold)
	require.Less(t, AutoScore(lookup), autoThreshold)
	for auto, want := range map[Auto][2]bool{
		AutoQuestions: {true, false},
		"":            {true, false},
		AutoAlways:    {true, true},
		AutoOff:       {false, false},
	} {
		assert.Equal(t, want, [2]bool{auto.Starts(question), auto.Starts(lookup)}, "%q", auto)
	}
	assert.Equal(t, 1, autoThreshold, "the balanced setting, measured")
	assert.True(t, AutoQuestions.Starts("vitamin d dose winter"), "a score of 1 starts")
	assert.False(t, AutoQuestions.Starts("kafka consumer group rebalancing"), "a score of 0 doesn't")
}

// TestAuto_Values: ask.auto's values are Auto's, and its default is
// questions.
func TestAuto_Values(t *testing.T) {
	assert.Equal(t, []Auto{AutoQuestions, AutoAlways, AutoOff},
		[]Auto{config.AskAutoQuestions, config.AskAutoAlways, config.AskAutoOff})
	assert.Equal(t, AutoQuestions, Auto(config.Default().Ask.Auto))
}
