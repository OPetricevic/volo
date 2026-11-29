package intent

import "testing"

type entityCase struct {
	action, text, target, query string
}

func deref(p *string) string {
	if p == nil {
		return ""
	}
	return *p
}

func checkEntities(t *testing.T, cases []entityCase) (failed int) {
	t.Helper()
	for _, c := range cases {
		got := extractEntities(c.action, c.text)
		if got.Action != c.action || deref(got.Target) != c.target || deref(got.Query) != c.query {
			failed++
			t.Errorf("%s %q\n   want target=%q query=%q\n   got  action=%s target=%q query=%q url=%s",
				c.action, c.text, c.target, c.query, got.Action, deref(got.Target), deref(got.Query), got.ExecuteURL)
		}
	}
	return failed
}

// Development table: phrasings from data/heldout_eval.json and data/heldout2_eval.json that the extractor
// was built and tuned against. Passing it shows the rules work; it does not measure generalisation (see
// extract_fresh_test.go for phrasings written after the code was frozen).
var devEntityCases = []entityCase{
	// navigate
	{"navigate", "take me to my email", "my email", ""},
	{"navigate", "I'd like to visit wikipedia", "wikipedia", ""},
	{"navigate", "open up netflix", "netflix", ""},
	{"navigate", "go to amazon dot com", "amazon", ""},
	{"navigate", "bring up twitter", "twitter", ""},
	{"navigate", "head over to stack overflow", "stack overflow", ""},
	{"navigate", "pull up google maps", "google maps", ""},
	{"navigate", "show me the bbc website", "bbc", ""},
	{"navigate", "switch to my github", "github", ""},
	{"navigate", "open the new york times", "new york times", ""},
	{"navigate", "load hacker news", "hacker news", ""},
	{"navigate", "can you open reddit for me", "reddit", ""},
	{"navigate", "open my calendar", "google calendar", ""},
	{"navigate", "hop over to tumblr", "tumblr", ""},
	{"navigate", "bring me to rotten tomatoes", "rotten tomatoes", ""},
	{"navigate", "show the genius lyrics site", "genius", ""},
	{"navigate", "wolfram alpha", "wolfram alpha", ""},
	{"navigate", "open the weather channel", "weather channel", ""},
	{"navigate", "visit the hulu homepage", "hulu", ""},
	// open-and-search
	{"open-and-search", "search github for rust web frameworks", "github", "rust web frameworks"},
	{"open-and-search", "look for cheap headphones on amazon", "amazon", "cheap headphones"},
	{"open-and-search", "check wikipedia for the french revolution", "wikipedia", "french revolution"},
	{"open-and-search", "find a tutorial about docker on youtube", "youtube", "tutorial about docker"},
	{"open-and-search", "go to reddit and search for mechanical keyboards", "reddit", "mechanical keyboards"},
	{"open-and-search", "on stack overflow look up python list comprehension", "stack overflow", "python list comprehension"},
	{"open-and-search", "open twitter and find posts about the election", "twitter", "posts about the election"},
	{"open-and-search", "amazon wireless mouse", "amazon", "wireless mouse"},
	{"open-and-search", "look up the weather forecast on bbc", "bbc", "weather forecast"},
	{"open-and-search", "use linkedin to find product manager jobs", "linkedin", "product manager jobs"},
	{"open-and-search", "wikipedia alan turing", "wikipedia", "alan turing"},
	{"open-and-search", "search maps for coffee shops open now", "google maps", "coffee shops open now"},
	{"open-and-search", "over on ebay find a vintage camera", "ebay", "vintage camera"},
	{"open-and-search", "hacker news search for rust", "hacker news", "rust"},
	{"open-and-search", "reddit what is the best budget phone", "reddit", "what is the best budget phone"},
	{"open-and-search", "goodreads books about stoicism", "goodreads", "books about stoicism"},
	{"open-and-search", "see what zillow has for two bedroom apartments in austin", "zillow", "two bedroom apartments in austin"},
	{"open-and-search", "arxiv papers on diffusion models", "arxiv", "papers on diffusion models"},
	{"open-and-search", "use wolfram alpha to solve x squared minus four", "wolfram alpha", "solve x squared minus four"},
	{"open-and-search", "find the lyrics to hurt on genius", "genius", "lyrics to hurt"},
	{"open-and-search", "over at rotten tomatoes see the reviews for dune", "rotten tomatoes", "reviews for dune"},
	{"open-and-search", "check the weather channel for the weekend forecast", "weather channel", "weekend forecast"},
	{"open-and-search", "deezer search for podcasts about history", "deezer", "podcasts about history"},
	// open-and-play
	{"open-and-play", "put on some relaxing piano music", "youtube", "relaxing piano music"},
	{"open-and-play", "play bohemian rhapsody", "youtube", "bohemian rhapsody"},
	{"open-and-play", "I want to listen to jazz", "youtube", "jazz"},
	{"open-and-play", "start a lofi hip hop stream", "youtube", "lofi hip hop stream"},
	{"open-and-play", "play some workout music on spotify", "spotify", "workout music"},
	{"open-and-play", "can you play taylor swift", "youtube", "taylor swift"},
	{"open-and-play", "youtube play a cooking video for pasta", "youtube", "cooking video for pasta"},
	{"open-and-play", "queue up some classic rock", "youtube", "classic rock"},
	{"open-and-play", "play nirvana on youtube", "youtube", "nirvana"},
	{"open-and-play", "let's hear some ambient sounds", "youtube", "ambient sounds"},
	{"open-and-play", "spotify play chill vibes", "spotify", "chill vibes"},
	{"open-and-play", "put some focus music on", "youtube", "focus music"},
	{"open-and-play", "play a tutorial on knitting", "youtube", "tutorial on knitting"},
	{"open-and-play", "open youtube and play a guitar solo", "youtube", "guitar solo"},
	{"open-and-play", "fire up some bossa nova", "youtube", "bossa nova"},
	{"open-and-play", "can we get some thunderstorm sounds going", "youtube", "thunderstorm sounds"},
	{"open-and-play", "I'm in the mood for some synthwave", "youtube", "synthwave"},
	{"open-and-play", "play the new album by arctic monkeys on deezer", "deezer", "new album by arctic monkeys"},
	{"open-and-play", "open last fm and play my top tracks", "last fm", "my top tracks"},
	{"open-and-play", "get a podcast about space going", "youtube", "podcast about space"},
	{"open-and-play", "I feel like hearing some bach", "youtube", "bach"},
	{"open-and-play", "pull up my spotify and put on some jazz", "spotify", "jazz"}, // from the staging spot check
	{"open-and-play", "i feel like listening to some opera", "youtube", "opera"}, // failed on the first fresh run
	{"open-and-play", "put the beatles on", "youtube", "beatles"},
	{"open-and-play", "play acoustic covers on soundcloud", "soundcloud", "acoustic covers"},
	// browser-control
	{"browser-control", "scroll down a bit", "", "scroll-down"},
	{"browser-control", "go back", "", "back"},
	{"browser-control", "reload this page", "", "reload"},
	{"browser-control", "close this tab", "", "close-tab"},
	{"browser-control", "open a new tab", "", "new-tab"},
	{"browser-control", "scroll to the top", "", "scroll-top"},
	{"browser-control", "go forward", "", "forward"},
	{"browser-control", "take me back to the previous page", "", "back"},
	{"browser-control", "new tab please", "", "new-tab"},
	{"browser-control", "page down", "", "scroll-down"},
	{"browser-control", "scroll all the way down", "", "scroll-bottom"},
	{"browser-control", "stop loading", "", "stop"},
	{"browser-control", "go to the next tab", "", "next-tab"},
	{"browser-control", "previous tab", "", "previous-tab"},
	{"browser-control", "zoom in", "", "zoom-in"},
	{"browser-control", "take me to the last page i was on", "", "back"},
	{"browser-control", "undo that navigation", "", "back"},
	{"browser-control", "give me a fresh tab", "", "new-tab"},
	{"browser-control", "get rid of this tab", "", "close-tab"},
	{"browser-control", "make the text bigger", "", "zoom-in"},
	{"browser-control", "shrink the page a bit", "", "zoom-out"},
	{"browser-control", "jump to the top of the page", "", "scroll-top"},
	{"browser-control", "hit refresh", "", "reload"},
	{"browser-control", "move to the next tab", "", "next-tab"},
	{"browser-control", "bookmark this", "", "bookmark"},
	{"browser-control", "bring back the tab i just closed", "", "reopen-tab"},
	{"browser-control", "go full screen", "", "fullscreen"},
	{"browser-control", "open a private window", "", "incognito"},
	{"browser-control", "print this page", "", "print"},
	// search
	{"search", "what is the capital of australia", "", "what is the capital of australia"},
	{"search", "can you look up the speed of light please", "", "the speed of light"},
	{"search", "google best pizza in chicago", "", "best pizza in chicago"},
}

func TestExtractEntities_DevTable(t *testing.T) {
	failed := checkEntities(t, devEntityCases)
	t.Logf("dev table: %d/%d correct", len(devEntityCases)-failed, len(devEntityCases))
}

func TestExtractEntities_URLs(t *testing.T) {
	cases := []struct{ action, text, wantURL string }{
		{"navigate", "open youtube", "https://www.youtube.com"},
		{"open-and-search", "search github for rust web frameworks", "https://github.com/search?q=rust+web+frameworks"},
		{"open-and-play", "play some workout music on spotify", "https://open.spotify.com/search/workout%20music"},
		{"open-and-play", "play jazz", "https://www.youtube.com/results?search_query=jazz"},
		{"search", "what is a black hole", "https://www.google.com/search?q=what+is+a+black+hole"},
		// a site we do not know: a Google search for its name plus the query, never an invented domain
		{"open-and-search", "find hiking boots on rei", "https://www.google.com/search?q=rei+hiking+boots"},
	}
	for _, c := range cases {
		if got := extractEntities(c.action, c.text).ExecuteURL; got != c.wantURL {
			t.Errorf("%s %q: url = %q, want %q", c.action, c.text, got, c.wantURL)
		}
	}
}

func TestExtractEntities_BrowserControlHasNoURL(t *testing.T) {
	if got := extractEntities("browser-control", "go back"); got.ExecuteURL != "" || got.Target != nil {
		t.Errorf("browser-control should carry only the control name, got %+v", got)
	}
}

func TestExtractEntities_NeverEmptyForSearch(t *testing.T) {
	// A transcript that is all filler must still yield a usable search rather than an empty query.
	got := extractEntities("search", "please")
	if deref(got.Query) == "" {
		t.Error("empty query for filler-only transcript")
	}
}
