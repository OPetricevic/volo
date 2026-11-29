package intent

import (
	"net/url"
	"regexp"
	"sort"
	"strings"
)

// Entity extraction for model-decided intents.
//
// The ONNX model returns only an intent ("open-and-search"). To make that result executable the API also
// needs the site, the search text and a URL. extractEntities fills those in with rules: a registry of
// well-known sites (with their search URLs), per-intent phrase stripping, and a best guess at the site
// name when it is not in the registry. It is a heuristic, not a parser: it is tested on a table of
// phrasings (extract_test.go), and a guessed unknown site falls back to a Google search for the name.

type siteInfo struct {
	name   string   // canonical Target
	url    string   // home page
	search string   // search URL template, %s = query ("" when the site has no usable search URL)
	spoken []string // other spoken names
}

func site(name, homeURL, search string, spoken ...string) siteInfo {
	return siteInfo{name: name, url: homeURL, search: search, spoken: spoken}
}

var siteRegistry = []siteInfo{
	site("youtube", "https://www.youtube.com", "https://www.youtube.com/results?search_query=%s", "you tube"),
	site("spotify", "https://open.spotify.com", "https://open.spotify.com/search/%s"),
	site("github", "https://github.com", "https://github.com/search?q=%s"),
	site("reddit", "https://www.reddit.com", "https://www.reddit.com/search/?q=%s"),
	site("twitter", "https://x.com", "https://x.com/search?q=%s", "x dot com"),
	site("gmail", "https://mail.google.com", ""),
	site("netflix", "https://www.netflix.com", "https://www.netflix.com/search?q=%s"),
	site("twitch", "https://www.twitch.tv", "https://www.twitch.tv/search?term=%s"),
	site("wikipedia", "https://en.wikipedia.org", "https://en.wikipedia.org/w/index.php?search=%s", "wiki"),
	site("amazon", "https://www.amazon.com", "https://www.amazon.com/s?k=%s"),
	site("ebay", "https://www.ebay.com", "https://www.ebay.com/sch/i.html?_nkw=%s"),
	site("linkedin", "https://www.linkedin.com", "https://www.linkedin.com/search/results/all/?keywords=%s"),
	site("stack overflow", "https://stackoverflow.com", "https://stackoverflow.com/search?q=%s", "stackoverflow"),
	site("hacker news", "https://news.ycombinator.com", "https://hn.algolia.com/?q=%s"),
	site("google maps", "https://www.google.com/maps", "https://www.google.com/maps/search/%s", "maps"),
	site("google drive", "https://drive.google.com", "https://drive.google.com/drive/search?q=%s"),
	site("google docs", "https://docs.google.com", ""),
	site("google calendar", "https://calendar.google.com", "", "my calendar", "calendar"),
	site("google", "https://www.google.com", "https://www.google.com/search?q=%s"),
	site("bbc", "https://www.bbc.com", "https://www.bbc.co.uk/search?q=%s", "the bbc"),
	site("cnn", "https://www.cnn.com", "https://edition.cnn.com/search?q=%s"),
	site("new york times", "https://www.nytimes.com", "https://www.nytimes.com/search?query=%s", "the new york times", "nytimes", "ny times"),
	site("guardian", "https://www.theguardian.com", "https://www.theguardian.com/search?q=%s", "the guardian"),
	site("imdb", "https://www.imdb.com", "https://www.imdb.com/find/?q=%s"),
	site("pinterest", "https://www.pinterest.com", "https://www.pinterest.com/search/pins/?q=%s"),
	site("npm", "https://www.npmjs.com", "https://www.npmjs.com/search?q=%s"),
	site("pypi", "https://pypi.org", "https://pypi.org/search/?q=%s"),
	site("mdn", "https://developer.mozilla.org", "https://developer.mozilla.org/en-US/search?q=%s"),
	site("duckduckgo", "https://duckduckgo.com", "https://duckduckgo.com/?q=%s", "duck duck go"),
	site("bing", "https://www.bing.com", "https://www.bing.com/search?q=%s"),
	site("facebook", "https://www.facebook.com", "https://www.facebook.com/search/top?q=%s"),
	site("instagram", "https://www.instagram.com", ""),
	site("tiktok", "https://www.tiktok.com", "https://www.tiktok.com/search?q=%s"),
	site("whatsapp", "https://web.whatsapp.com", "", "whatsapp web"),
	site("slack", "https://slack.com", ""),
	site("notion", "https://www.notion.so", ""),
	site("figma", "https://www.figma.com", ""),
	site("trello", "https://trello.com", ""),
	site("chatgpt", "https://chatgpt.com", "", "chat gpt"),
	site("apple music", "https://music.apple.com", "https://music.apple.com/us/search?term=%s"),
	site("youtube music", "https://music.youtube.com", "https://music.youtube.com/search?q=%s"),
	site("amazon music", "https://music.amazon.com", "https://music.amazon.com/search/%s"),
	site("bandcamp", "https://bandcamp.com", "https://bandcamp.com/search?q=%s"),
	site("soundcloud", "https://soundcloud.com", "https://soundcloud.com/search?q=%s"),
	site("tidal", "https://tidal.com", "https://listen.tidal.com/search?q=%s"),
	site("pandora", "https://www.pandora.com", "https://www.pandora.com/search/%s"),
	site("deezer", "https://www.deezer.com", "https://www.deezer.com/search/%s"),
	site("last fm", "https://www.last.fm", "https://www.last.fm/search?q=%s", "lastfm"),
	site("genius", "https://genius.com", "https://genius.com/search?q=%s"),
	site("vimeo", "https://vimeo.com", "https://vimeo.com/search?q=%s"),
	site("etsy", "https://www.etsy.com", "https://www.etsy.com/search?q=%s"),
	site("walmart", "https://www.walmart.com", "https://www.walmart.com/search?q=%s"),
	site("airbnb", "https://www.airbnb.com", ""),
	site("booking", "https://www.booking.com", "", "booking dot com"),
	site("tripadvisor", "https://www.tripadvisor.com", "https://www.tripadvisor.com/Search?q=%s"),
	site("yelp", "https://www.yelp.com", "https://www.yelp.com/search?find_desc=%s"),
	site("medium", "https://medium.com", "https://medium.com/search?q=%s"),
	site("quora", "https://www.quora.com", "https://www.quora.com/search?q=%s"),
	site("coursera", "https://www.coursera.org", "https://www.coursera.org/search?query=%s"),
	site("udemy", "https://www.udemy.com", "https://www.udemy.com/courses/search/?q=%s"),
	site("khan academy", "https://www.khanacademy.org", ""),
	site("espn", "https://www.espn.com", "https://www.espn.com/search/_/q/%s"),
	site("discord", "https://discord.com", ""),
	site("paypal", "https://www.paypal.com", ""),
	site("dropbox", "https://www.dropbox.com", ""),
	site("zoom", "https://zoom.us", ""),
	site("outlook", "https://outlook.live.com", ""),
	site("yahoo finance", "https://finance.yahoo.com", "https://finance.yahoo.com/lookup?s=%s"),
	site("product hunt", "https://www.producthunt.com", "https://www.producthunt.com/search?q=%s"),
	site("dev to", "https://dev.to", "https://dev.to/search?q=%s"),
	site("gitlab", "https://gitlab.com", "https://gitlab.com/search?search=%s"),
	site("docker hub", "https://hub.docker.com", "https://hub.docker.com/search?q=%s"),
	site("kaggle", "https://www.kaggle.com", "https://www.kaggle.com/search?q=%s"),
	site("unsplash", "https://unsplash.com", "https://unsplash.com/s/photos/%s"),
	site("pexels", "https://www.pexels.com", "https://www.pexels.com/search/%s/"),
	site("steam", "https://store.steampowered.com", "https://store.steampowered.com/search/?term=%s"),
	site("disney plus", "https://www.disneyplus.com", ""),
	site("prime video", "https://www.primevideo.com", ""),
	site("hulu", "https://www.hulu.com", "https://www.hulu.com/search?q=%s"),
	site("crunchyroll", "https://www.crunchyroll.com", "https://www.crunchyroll.com/search?q=%s"),
	site("audible", "https://www.audible.com", "https://www.audible.com/search?keywords=%s"),
	site("craigslist", "https://craigslist.org", ""),
	site("zillow", "https://www.zillow.com", ""),
	site("goodreads", "https://www.goodreads.com", "https://www.goodreads.com/search?q=%s"),
	site("rotten tomatoes", "https://www.rottentomatoes.com", "https://www.rottentomatoes.com/search?search=%s"),
	site("wikihow", "https://www.wikihow.com", "https://www.wikihow.com/wikiHowTo?search=%s"),
	site("arxiv", "https://arxiv.org", "https://arxiv.org/search/?query=%s"),
	site("nasa", "https://www.nasa.gov", ""),
	site("wolfram alpha", "https://www.wolframalpha.com", "https://www.wolframalpha.com/input?i=%s", "wolfram"),
	site("flickr", "https://www.flickr.com", "https://www.flickr.com/search/?text=%s"),
	site("tumblr", "https://www.tumblr.com", "https://www.tumblr.com/search/%s"),
	site("dribbble", "https://dribbble.com", "https://dribbble.com/search/%s"),
	site("weather channel", "https://weather.com", "", "the weather channel"),
}

var (
	siteRE       *regexp.Regexp
	siteSearchRE *regexp.Regexp
	siteByName   = map[string]*siteInfo{}
)

func init() {
	var names []string
	for i := range siteRegistry {
		s := &siteRegistry[i]
		for _, n := range append([]string{s.name}, s.spoken...) {
			siteByName[n] = s
			names = append(names, regexp.QuoteMeta(n))
		}
	}
	// longest first so "google maps" wins over "google", "apple music" over nothing, "the bbc" over "bbc"
	sort.Slice(names, func(i, j int) bool { return len(names[i]) > len(names[j]) })
	alt := strings.Join(names, "|")
	siteRE = regexp.MustCompile(`\b(` + alt + `)\b`)
	// Phrasings that name a known site as the place to search, so unambiguous that a plain-search verdict
	// from the model is overridden: "search wikipedia for X", "hacker news search for X", "look up X on bbc".
	// A bare "<site> <words>" is NOT included: "amazon river length" is a search, not a search on Amazon.
	siteSearchRE = regexp.MustCompile(`^(?:(?:search|check|browse|look on|look at)\s+(?:the\s+)?(?:` + alt + `)\s+for\s+\S.*` +
		`|(?:` + alt + `)\s+search\b.*` +
		`|(?:search for|search|look up|find|look for)\s+.+\s+(?:on|at|in)\s+(?:the\s+)?(?:` + alt + `))$`)
}

// looksLikeSiteSearch reports whether the transcript explicitly asks to search on a known site.
func looksLikeSiteSearch(transcript string) bool {
	return siteSearchRE.MatchString(stripFillers(normalizeText(transcript)))
}

var (
	leadFillerRE   = regexp.MustCompile(`^(?:hey|okay|ok|um|uh|so|well|please|can you|could you|would you|go ahead and|just|i want to|i'd like to|i would like to|i need to|i wanna|let's|lets|let me|i feel like|i could use|i'm in the mood for)\s+`)
	tailFillerRE   = regexp.MustCompile(`\s+(?:please|for me|real quick|thanks|thank you)$`)
	articleRE      = regexp.MustCompile(`^(?:the|a|an|some)\s+`)
	punctRE        = regexp.MustCompile(`[^a-z0-9\s'.-]`)
	spaceRE        = regexp.MustCompile(`\s+`)
	siteWordTailRE = regexp.MustCompile(`\s+(?:website|web site|site|homepage|home page|page|app)$`)
)

func normalizeText(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	s = punctRE.ReplaceAllString(s, " ")
	s = spaceRE.ReplaceAllString(s, " ")
	return strings.TrimSpace(s)
}

// stripFillers removes politeness and hesitation at both ends ("can you ... please").
func stripFillers(s string) string {
	for {
		t := leadFillerRE.ReplaceAllString(s, "")
		t = tailFillerRE.ReplaceAllString(t, "")
		if t == s {
			return strings.TrimSpace(s)
		}
		s = t
	}
}

func stripArticle(s string) string { return articleRE.ReplaceAllString(s, "") }

func findSiteMention(text string) (*siteInfo, int, int) {
	loc := siteRE.FindStringSubmatchIndex(text)
	if loc == nil {
		return nil, 0, 0
	}
	return siteByName[text[loc[2]:loc[3]]], loc[2], loc[3]
}

func escapeFor(template, query string) string {
	enc := url.QueryEscape(query)
	if strings.Contains(template, "/search/%s") || strings.Contains(template, "/s/photos/%s") ||
		strings.Contains(template, "/Search/%s") {
		enc = url.PathEscape(query)
	}
	return strings.ReplaceAll(template, "%s", enc)
}

func googleSearchURL(query string) string {
	return "https://www.google.com/search?q=" + url.QueryEscape(query)
}

func searchURLFor(s *siteInfo, query string) string {
	if s.search != "" {
		return escapeFor(s.search, query)
	}
	// No search URL known: a Google search restricted to the site's name still gets the user close.
	return googleSearchURL(s.name + " " + query)
}

func strp(s string) *string { return &s }

// extractEntities builds an executable Result for an intent the model decided.
func extractEntities(action, transcript string) Result {
	text := stripFillers(normalizeText(transcript))
	switch action {
	case "browser-control":
		return extractBrowserControl(text)
	case "navigate":
		return extractNavigate(text)
	case "open-and-search":
		return extractOpenAndSearch(text)
	case "open-and-play":
		return extractOpenAndPlay(text)
	default:
		return extractSearch(text, transcript)
	}
}

// ─── search ───────────────────────────────────────────────────────────────

var searchLeadRE = regexp.MustCompile(`^(?:search the web for|search for|search|look up|find out|find|google|tell me about|i want to know about|learn about|read about|show me results for|info on|what do you know about)\s+`)

func extractSearch(text, original string) Result {
	q := stripFillers(searchLeadRE.ReplaceAllString(text, ""))
	if q == "" {
		q = normalizeText(original)
	}
	return Result{Action: "search", Query: strp(q), ExecuteURL: googleSearchURL(q)}
}

// ─── browser-control ──────────────────────────────────────────────────────

var controlRules = []struct {
	re   *regexp.Regexp
	name string
}{
	{regexp.MustCompile(`\b(?:reopen|restore|bring back|undo close)\b|open the tab (?:i|you) (?:just )?closed|(?:last|closed) tab i (?:just )?closed`), "reopen-tab"},
	{regexp.MustCompile(`incognito|private (?:window|tab|browsing)`), "incognito"},
	{regexp.MustCompile(`\bduplicate\b|\bclone\b|copy of this tab`), "duplicate-tab"},
	{regexp.MustCompile(`\bmute\b|\bunmute\b|silence this tab`), "mute-tab"},
	{regexp.MustCompile(`(?:exit|leave) full ?screen`), "exit-fullscreen"},
	{regexp.MustCompile(`full ?screen`), "fullscreen"},
	{regexp.MustCompile(`\bprint`), "print"},
	{regexp.MustCompile(`bookmark`), "bookmark"},
	{regexp.MustCompile(`find (?:in|on) (?:this |the )?page`), "find-in-page"},
	{regexp.MustCompile(`reset (?:the )?zoom|default zoom|actual size`), "zoom-reset"},
	{regexp.MustCompile(`zoom in|bigger|larger|enlarge|increase the zoom`), "zoom-in"},
	{regexp.MustCompile(`zoom out|smaller|shrink|decrease the zoom`), "zoom-out"},
	{regexp.MustCompile(`next tab|tab to the right|right tab`), "next-tab"},
	{regexp.MustCompile(`previous tab|last tab|tab to the left|left tab`), "previous-tab"},
	{regexp.MustCompile(`top of the page|to the top|all the way up|jump to the top`), "scroll-top"},
	{regexp.MustCompile(`bottom of the page|to the bottom|all the way down|jump to the bottom`), "scroll-bottom"},
	{regexp.MustCompile(`scroll up|page up|go up|move up`), "scroll-up"},
	{regexp.MustCompile(`scroll down|page down|go down|move down`), "scroll-down"},
	{regexp.MustCompile(`^(?:close|shut|kill|get rid of|exit)\b|\b(?:close|shut|kill|get rid of) (?:this|the|current)`), "close-tab"},
	{regexp.MustCompile(`new tab|another tab|fresh tab|(?:open|create|start) a tab|new window`), "new-tab"},
	{regexp.MustCompile(`reload|refresh|update the page|hit refresh`), "reload"},
	{regexp.MustCompile(`\bstop\b|cancel loading`), "stop"},
	{regexp.MustCompile(`\bforward\b|next page`), "forward"},
	{regexp.MustCompile(`\bback\b|previous page|last page|undo that navigation|undo (?:the )?navigation|return to the`), "back"},
	{regexp.MustCompile(`\bhome(?:page)?\b`), "home"},
}

func extractBrowserControl(text string) Result {
	for _, r := range controlRules {
		if r.re.MatchString(text) {
			return Result{Action: "browser-control", Query: strp(r.name)}
		}
	}
	return Result{Action: "browser-control"}
}

// ─── navigate ─────────────────────────────────────────────────────────────

// Tokens that make up the "verb part" of a navigation request ("take me over to ...").
var navFrameWords = map[string]bool{}

func init() {
	for _, w := range strings.Fields(`open up go to the on over check out take me bring pull head hop swing by visit launch
		load show navigate switch jump get see let wanna can i land be a look at id i'd like want need you could just please
		hey okay um uh so let's`) {
		navFrameWords[w] = true
	}
}

// stripNavFrame drops the leading request words and trailing "website/homepage" from a navigate request.
func stripNavFrame(text string) string {
	words := strings.Fields(text)
	i := 0
	for i < len(words)-1 && navFrameWords[words[i]] {
		i++
	}
	return siteWordTailRE.ReplaceAllString(strings.Join(words[i:], " "), "")
}

func extractNavigate(text string) Result {
	if s, _, _ := findSiteMention(text); s != nil {
		return Result{Action: "navigate", Target: strp(s.name), ExecuteURL: s.url}
	}
	name := stripArticle(stripNavFrame(text))
	if strings.Contains(name, ".") && !strings.Contains(name, " ") {
		u := name
		if !strings.HasPrefix(u, "http") {
			u = "https://" + u
		}
		return Result{Action: "navigate", Target: strp(name), ExecuteURL: u}
	}
	return Result{Action: "navigate", Target: strp(name), ExecuteURL: googleSearchURL(name)}
}

// ─── open-and-search ──────────────────────────────────────────────────────

// Frame phrases removed from the front of the leftover text once the site is out of it.
var queryFrameRE = regexp.MustCompile(`^(?:(?:open|go to|use|visit|browse|check|search for|search|look up|look for|look on|look at|look|find me|find|hunt for|see what has on|see what has for|see what|see the|see|show me|type|run a search on|do a search for|do a|run a|pull up|get|and then|and|then|to find|to see|to search for|to look up|for|on|at|in|from|into|over on|over at|over|up|me|to)\s+)+`)

func cleanQuery(q string) string {
	q = stripFillers(strings.TrimSpace(q))
	q = queryFrameRE.ReplaceAllString(q, "")
	q = stripArticle(q)
	q = regexp.MustCompile(`\s+(?:on|at|in|from|into|using|via)$`).ReplaceAllString(q, "")
	return strings.TrimSpace(q)
}

var (
	// "on X", "at X", "over at X", "using X" right before the end or before the verb ("over at X see ...").
	siteLeadGuessRE = regexp.MustCompile(`^(?:over on|over at|on|at|in|using|use|via)\s+(?:the\s+)?(.+?)\s+(?:and\s+|to\s+)?(?:search|see|find|look|check|get|show|read|browse|type|for)\b`)
	// "search X for ...", "check X for ...", "use X to ..."
	siteVerbGuessRE = regexp.MustCompile(`^(?:search|browse|check|look at|look on|use|open|go to|visit|hunt)\s+(?:the\s+)?([a-z0-9.']+(?:\s[a-z0-9.']+)?)\s+(?:for|to find|and search|and find|and look|to see)\s+`)
	// "... on X" at the very end, single word
	siteTrailGuessRE = regexp.MustCompile(`\s(?:on|at|in|from|into|via)\s+(?:the\s+)?([a-z0-9.']+)$`)
)

var verbStart = map[string]bool{}

func init() {
	for _, w := range strings.Fields(`search find look hunt see show get type pull check browse use open go visit run do i want
		what how can could please hey play put start queue turn stream let`) {
		verbStart[w] = true
	}
}

// splitSite finds the site mention and returns it with the text left after removing it.
func splitSite(text string) (*siteInfo, string, string) {
	if s, start, end := findSiteMention(text); s != nil {
		if strings.HasSuffix(text[:start], "my ") { // "my spotify": the possessive is not part of the query
			start -= len("my ")
		}
		rest := strings.TrimSpace(spaceRE.ReplaceAllString(text[:start]+" "+text[end:], " "))
		return s, s.name, rest
	}
	return nil, "", text
}

func guessSite(text string) (name, rest string) {
	if m := siteLeadGuessRE.FindStringSubmatchIndex(text); m != nil {
		return text[m[2]:m[3]], strings.TrimSpace(text[m[3]:])
	}
	if m := siteVerbGuessRE.FindStringSubmatchIndex(text); m != nil {
		return text[m[2]:m[3]], strings.TrimSpace(text[m[1]:])
	}
	first := strings.SplitN(text, " ", 2)[0]
	if !verbStart[first] {
		// "goodreads books about stoicism": a leading word that is not a verb is the site.
		parts := strings.SplitN(text, " ", 2)
		if len(parts) == 2 {
			return parts[0], parts[1]
		}
	}
	if m := siteTrailGuessRE.FindStringSubmatchIndex(text); m != nil {
		return text[m[2]:m[3]], strings.TrimSpace(text[:m[0]])
	}
	return "", text
}

func extractOpenAndSearch(text string) Result {
	if s, _, rest := splitSite(text); s != nil {
		q := cleanQuery(rest)
		if q == "" {
			return Result{Action: "navigate", Target: strp(s.name), ExecuteURL: s.url}
		}
		return Result{Action: "open-and-search", Target: strp(s.name), Query: strp(q), ExecuteURL: searchURLFor(s, q)}
	}
	name, rest := guessSite(text)
	q := cleanQuery(rest)
	if name == "" {
		return Result{Action: "search", Query: strp(q), ExecuteURL: googleSearchURL(q)}
	}
	return Result{Action: "open-and-search", Target: strp(name), Query: strp(q), ExecuteURL: googleSearchURL(name + " " + q)}
}

// ─── open-and-play ────────────────────────────────────────────────────────

var playFrameRE = regexp.MustCompile(`^(?:(?:open|go to|pull up|bring up|and|then|play me|play|put on|put|turn on|start up|start playing|start|queue up|queue|stream|let's hear|let's listen to|i want to listen to|i wanna hear|i feel like listening to|i feel like hearing|hearing|i'd like to hear|throw on|spin|fire up|blast|get|let|can we get|can we|something like|something|some|on|at|in|from|to listen to|listening to|listen to|hear)\s+)+`)

var playTailRE = regexp.MustCompile(`\s+(?:going|playing|on|roll|rolling|please)$`)

func extractOpenAndPlay(text string) Result {
	// Only registry sites are recognised here: a trailing "on X" is as likely to be part of the media
	// ("a tutorial on knitting") as a player, so it is never guessed.
	s, _, rest := splitSite(text)
	q := stripFillers(rest)
	q = playFrameRE.ReplaceAllString(q, "")
	q = playTailRE.ReplaceAllString(q, "")
	q = strings.TrimSpace(stripArticle(q))
	res := Result{Action: "open-and-play", Query: strp(q)}
	switch {
	case s != nil:
		res.Target = strp(s.name)
		res.ExecuteURL = searchURLFor(s, q)
	default:
		// No player named: YouTube is the one every browser can play from without an account.
		yt := siteByName["youtube"]
		res.Target = strp(yt.name)
		res.ExecuteURL = searchURLFor(yt, q)
	}
	return res
}
