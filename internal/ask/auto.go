package ask

import (
	"regexp"
	"strings"
	"unicode"

	"github.com/samsar/curio/internal/config"
)

// Auto is when the dashboard starts an answer by itself, as the person's
// Enter shows a search's results (ask.auto): for a search that reads as a
// question (AutoScore at autoThreshold or more), for every search, or
// never. Whatever it says, a search that doesn't start one offers it.
type Auto string

// The values of ask.auto. "" is AutoQuestions, the default.
const (
	AutoQuestions Auto = config.AskAutoQuestions
	AutoAlways    Auto = config.AskAutoAlways
	AutoOff       Auto = config.AskAutoOff
)

// autoThreshold is the score at which a search starts its answer by
// itself under AutoQuestions: the balanced setting of the measurement
// (docs/decisions.md "Dashboard: one box that searches and answers"),
// the fewest wrong starts plus misses on the synthetic set's dev split.
const autoThreshold = 1

// Starts reports whether a search of question, the person's own Enter,
// starts its answer by itself under a.
func (a Auto) Starts(question string) bool {
	switch a {
	case AutoAlways:
		return true
	case AutoOff:
		return false
	case AutoQuestions:
	}
	return AutoScore(question) >= autoThreshold
}

// AutoScore is how much question reads as one an answer serves rather
// than a page: the word rules of the measurement, R, by its words alone,
// so deciding costs no model call, waits in no queue and is the same
// every time, as RouteFor's routing is, whose route it reuses. Points
// are added for
//
//   - a question word or an auxiliary first, or an imperative (explain,
//     compare, summarize, list, tell, "give me tips"…), or a ", what…"
//     tail: 2;
//   - a "?": 2;
//   - a summary noun (gist, takeaways, key points, overview of…): 2;
//   - a route of RouteFor's other than the answer: 3;
//   - an answer-like phrase (difference between, worth it, how long,
//     best way, dose…): 1;
//   - the person's own problem ("my X keeps…"): 1;
//
// and taken away for a remembered page pointed at ("find the post…",
// "that article about…"), 3, and a page's noun at the end
// ("…video", "…book", "…app"), 3, unless a summary noun is there too.
//
// Its word lists are English, so a question in another language scores
// on its "?" alone. It is a port of the measurement's script, exact on
// every input it scored: words are the maximal runs of ASCII letters and
// digits of the text lowercased as Python lowercases it, and its patterns
// read "\b" and "\s" as Python's do, every letter and digit a word's
// (autoText).
func AutoScore(question string) int {
	t := pyStrip(pyLower(question))
	re := autoText(t)
	words := strings.FieldsFunc(t, func(r rune) bool { return (r < 'a' || r > 'z') && (r < '0' || r > '9') })
	first, at := autoFirstWord(words)
	summary := matchesAny(autoSummary, re)
	score := 0
	if strings.Contains(t, "?") {
		score += 2
	}
	if autoQuestionWords[first] || autoAuxiliaries[first] || autoImperative(words, first, at, re) ||
		autoCommaQuestion.MatchString(re) {
		score += 2
	}
	if summary {
		score += 2
	}
	if RouteFor(question) != RouteAnswer {
		score += 3
	}
	if matchesAny(autoAnswerLike, re) {
		score++
	}
	if autoFirstPerson.MatchString(re) && !autoMyLibrary.MatchString(re) {
		score++
	}
	if matchesAny(autoPointer, strings.Join(words, " ")) && !autoReported.MatchString(re) {
		score -= 3
	}
	if autoPageTail.MatchString(re) && !summary {
		score -= 3
	}
	return score
}

// autoFirstWord is the first of words past the polite openers ("please",
// "hey", "quick question"…), never the last word, and where it is:
// "remind" opens "remind me", an imperative, rather than being passed
// over. "" for no words.
func autoFirstWord(words []string) (string, int) {
	i := 0
	for i < len(words)-1 && autoPolite[words[i]] && (words[i] != "remind" || words[i+1] != "me") {
		i++
	}
	if len(words) == 0 {
		return "", 0
	}
	return words[i], i
}

// autoImperative reports whether the first word, at at in words, asks for
// an answer as an imperative: one of autoImperatives ("list" unless it
// opens "list of", a page's name), or "give me" and advice or an overview
// ("give me tips", "give me an overview"), not a page ("give me the link").
func autoImperative(words []string, first string, at int, text string) bool {
	if autoImperatives[first] && (first != "list" || at+1 >= len(words) || words[at+1] != "of") {
		return true
	}
	return first == "give" && len(words) > at+2 && words[at+1] == "me" && autoGiveAnswer[words[at+2]] &&
		!autoGivePage.MatchString(text)
}

func matchesAny(res []*regexp.Regexp, s string) bool {
	for _, re := range res {
		if re.MatchString(s) {
			return true
		}
	}
	return false
}

// pyLower is s lowercased as Python's str.lower() lowercases it: as Go's
// strings.ToLower, but for U+0130, whose lowercase is two code points, an
// "i" and a combining dot, so "İs" is two words, as the script read it.
func pyLower(s string) string {
	return strings.ToLower(strings.ReplaceAll(s, "\u0130", "i\u0307"))
}

// pyStrip is s without the whitespace Python's str.strip() takes off its
// ends: Go's unicode.IsSpace, and the four separators U+001C to U+001F.
func pyStrip(s string) string { return strings.TrimFunc(s, pySpace) }

func pySpace(r rune) bool { return unicode.IsSpace(r) || (r >= 0x1c && r <= 0x1f) }

// autoText is t as autoScore's patterns read it: each letter or digit
// outside ASCII, a word's character to Python's "\b", as "_", which no
// pattern names, so that Go's "\b", which knows ASCII alone, finds the
// same boundaries. A pattern's "\s" is pyWhite, Python's whitespace.
func autoText(t string) string {
	return strings.Map(func(r rune) rune {
		if r > unicode.MaxASCII && (unicode.IsLetter(r) || unicode.IsNumber(r)) {
			return '_'
		}
		return r
	}, t)
}

// pyWhite is Python's "\s" in a str pattern.
const pyWhite = `[\t\n\v\f\r\x1c-\x1f \x{85}\x{a0}\x{1680}\x{2000}-\x{200a}\x{2028}\x{2029}\x{202f}\x{205f}\x{3000}]`

func mustAll(patterns ...string) []*regexp.Regexp {
	out := make([]*regexp.Regexp, len(patterns))
	for i, p := range patterns {
		out[i] = regexp.MustCompile(p)
	}
	return out
}

// The word lists of AutoScore, the measurement's, closed and English.
var (
	autoQuestionWords = set("how", "why", "what", "when", "where", "which", "who", "whom", "whose", "whats", "hows",
		"wheres", "whos")
	autoAuxiliaries = set("is", "are", "was", "were", "am", "do", "does", "did", "can", "could", "should", "would",
		"will", "has", "have", "had", "isn", "aren", "doesn", "don", "didn", "shall", "may", "might", "must", "wasn",
		"weren")
	autoImperatives = set("explain", "compare", "summarize", "summarise", "list", "describe", "outline", "teach",
		"walk", "recommend", "suggest", "contrast", "define", "sum", "help", "remind", "plan", "tell", "analyze",
		"analyse", "evaluate", "clarify", "brainstorm", "advise", "break", "tldr", "eli5", "overview", "summary")
	autoPolite = set("please", "pls", "hey", "ok", "okay", "so", "quick", "question", "q", "um", "hmm", "curio",
		"just", "and", "also", "btw", "remind")
	// autoGiveAnswer are the words after "give me" that ask for advice or
	// an overview, not a page.
	autoGiveAnswer = set("an", "tips", "advice", "ideas", "the", "a", "some", "my", "examples", "reasons", "steps")
)

// The patterns of AutoScore, the measurement's, each read on the text
// lowercased and trimmed (autoText), but autoPointer's, read on its words
// joined by spaces.
var (
	autoAnswerLike = mustAll(`\bdifference between\b`, `\bpros and cons\b`, `\bworth it\b`, `\bhow long\b`,
		`\bhow much\b`, `\bhow many\b`, `\bbest way\b`, `\bshould i\b`, `\bconsensus\b`, `\btakeaways?\b`,
		`\bkey (points|ideas)\b`, `\bgist\b`, `\btl;?dr\b`, `\boverview of\b`, `\bsummary of\b`, `\baccording to\b`,
		`\bwhat to\b`, `\bhow to\b`, `\btips (for|on)\b`, `\bwhy (do|does|did|is|are)\b`, `\bvs\.?\b.*\bfor\b`,
		`\bor\b.*\bfor (a|me|my)\b`, `\bmain arguments\b`, `\bcause\b`, `\breason\b`,
		`\bfrom my (library|bookmarks|saves)\b`, `\bwhat i saved\b`,
		`\b(cheapest|best|fastest|easiest|quickest|safest|simplest|right) (way|time|month|place)s?\b`,
		`\b(dose|dosage|frequency|formula|trade-?offs|necessary|priority|timing|healthy|safe|recommended|ideal|`+
			`enough|realistic)\b`,
		`\bi saved (on|about)\b`, `\bmy interests\b`, `\bhow come\b`, `\bfix\b`, `\bhow (do|does|can|should) (i|you|we)\b`)
	autoSummary = mustAll(`\bgist\b`, `\btl;?dr\b`, `\btakeaways?\b`, `\bkey (points|ideas|lessons)\b`,
		`\bmain (arguments|points|ideas)\b`, `\bsummary of\b`, `\boverview of\b`, `\bin short\b`, `\bconsensus\b`,
		`\bin a nutshell\b`)
	autoCommaQuestion = regexp.MustCompile(`,` + pyWhite + `*(what|why|how|which|where|when|who|is|are|does|do|can|` +
		`should|any)\b`)
	autoPointer = mustAll(
		`^(what|where|which)( (was|is|s|had|did i see))? (that|the) ([a-z0-9]+ ){0,3}(article|post|blog|video|site|`+
			`website|page|paper|essay|talk|thread|writeup|one|book|podcast|tweet|link|app|tool|repo|guide|tutorial|`+
			`thing|name)\b`,
		`^(where|which) (site|blog|article|post|video|page)`, `^(find|show|get|open|pull up)( me)? (that|the) `,
		`^remember (that|the) `, `^give me (that|the|a link)`, `\blink to\b`, `^where did i see\b`,
		`^which (article|post|blog|site|video|page|one)\b`,
		`^(that|the) [a-z0-9' -]*\b(article|post|blog|video|site|page|paper|essay|talk|thread|writeup|one|book|`+
			`podcast|tweet|interview)\b`)
	// autoReported is a page's words reported ("what did that post say"),
	// which a pointer at it asks an answer of.
	autoReported = regexp.MustCompile(`\b(say|says|said|argue|argued|claim|recommend|explain|explains)\b`)
	// autoPageTail is a page's noun, singular, at the end.
	autoPageTail = regexp.MustCompile(`\b(app|article|blog|book|calculator|channel|chart|cheatsheet|course|deck|` +
		`docs|episode|essay|explainer|extension|guide|link|list|newsletter|one|page|paper|pdf|playlist|podcast|` +
		`post|recipe|repo|review|site|slides|spreadsheet|talk|template|thing|thread|tool|tutorial|tweet|video|` +
		`website|whitepaper|writeup|zine)` + pyWhite + `*\??$`)
	autoFirstPerson = regexp.MustCompile(`^(i|i'm|im|my|we|our)\b`)
	autoMyLibrary   = regexp.MustCompile(`^my (bookmarks?|saved)\b`)
	autoGivePage    = regexp.MustCompile(`give me (a|the) (link|site|page|article)`)
)
