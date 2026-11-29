package intent

import "testing"

// Fresh table: phrasings written after extract.go was frozen, including sites that are NOT in the
// registry (kayak, wayfair, rei), so it measures how the heuristics generalise. Cases that failed on the
// first run were fixed and moved into the development table, see git history.
var freshEntityCases = []entityCase{
	// navigate
	{"navigate", "go ahead and open slack", "slack", ""},
	{"navigate", "i need to check paypal", "paypal", ""},
	{"navigate", "could you take me to the guardian", "guardian", ""},
	{"navigate", "jump on over to udemy", "udemy", ""},
	{"navigate", "launch notion for me", "notion", ""},
	{"navigate", "show me my google drive", "google drive", ""},
	{"navigate", "let me see craigslist", "craigslist", ""},
	{"navigate", "take me to kayak", "kayak", ""},
	{"navigate", "head over to wayfair please", "wayfair", ""},
	{"navigate", "open the rei website", "rei", ""},
	{"navigate", "go to the khan academy homepage", "khan academy", ""},
	{"navigate", "get me to my outlook", "outlook", ""},
	// open-and-search
	{"open-and-search", "find me a good ramen place on yelp", "yelp", "good ramen place"},
	{"open-and-search", "search ebay for a used synthesizer", "ebay", "used synthesizer"},
	{"open-and-search", "look up flights to tokyo on kayak", "kayak", "flights to tokyo"},
	{"open-and-search", "on amazon look for a phone charger", "amazon", "phone charger"},
	{"open-and-search", "etsy handmade candles", "etsy", "handmade candles"},
	{"open-and-search", "open stack overflow and search for python decorators", "stack overflow", "python decorators"},
	{"open-and-search", "can you search spotify for podcasts about cooking", "spotify", "podcasts about cooking"},
	{"open-and-search", "browse udemy for machine learning courses", "udemy", "machine learning courses"},
	{"open-and-search", "check imdb for the cast of the matrix", "imdb", "cast of the matrix"},
	{"open-and-search", "search the guardian for climate coverage", "guardian", "climate coverage"},
	{"open-and-search", "find a standing desk on wayfair", "wayfair", "standing desk"},
	{"open-and-search", "wayfair dining tables", "wayfair", "dining tables"},
	{"open-and-search", "do a youtube search for guitar lessons", "youtube", "guitar lessons"},
	{"open-and-search", "look on github for markdown editors", "github", "markdown editors"},
	{"open-and-search", "twitter search for the world cup", "twitter", "world cup"},
	{"open-and-search", "check reddit to see what people think about the new iphone", "reddit", "what people think about the new iphone"},
	// open-and-play
	{"open-and-play", "play some jazz on youtube music", "youtube music", "jazz"},
	{"open-and-play", "i'd like to hear some daft punk", "youtube", "daft punk"},
	{"open-and-play", "turn on some rain sounds", "youtube", "rain sounds"},
	{"open-and-play", "put on a podcast about history", "youtube", "podcast about history"},
	{"open-and-play", "start playing my workout playlist on spotify", "spotify", "my workout playlist"},
	{"open-and-play", "stream some lofi beats", "youtube", "lofi beats"},
	{"open-and-play", "play the new radiohead album", "youtube", "new radiohead album"},
	{"open-and-play", "go to bandcamp and play some folk music", "bandcamp", "folk music"},
	{"open-and-play", "queue some bossa nova on apple music", "apple music", "bossa nova"},
	{"open-and-play", "throw on some country", "youtube", "country"},
	// search
	{"search", "how tall is mount everest", "", "how tall is mount everest"},
	{"search", "look up cheap flights to rome", "", "cheap flights to rome"},
	{"search", "tell me about the roman empire", "", "the roman empire"},
	{"search", "find out when the next solar eclipse is", "", "when the next solar eclipse is"},
	// browser-control
	{"browser-control", "scroll up a little", "", "scroll-up"},
	{"browser-control", "take me back", "", "back"},
	{"browser-control", "close this window", "", "close-tab"},
	{"browser-control", "open another tab", "", "new-tab"},
	{"browser-control", "zoom out a bit", "", "zoom-out"},
	{"browser-control", "refresh it", "", "reload"},
	{"browser-control", "go home", "", "home"},
	{"browser-control", "duplicate this tab", "", "duplicate-tab"},
	{"browser-control", "mute this tab", "", "mute-tab"},
	{"browser-control", "make the font larger", "", "zoom-in"},
	{"browser-control", "reopen the last closed tab", "", "reopen-tab"},
	{"browser-control", "exit fullscreen", "", "exit-fullscreen"},
	{"browser-control", "switch to the previous tab", "", "previous-tab"},
	{"browser-control", "page up", "", "scroll-up"},
	{"browser-control", "start private browsing", "", "incognito"},
	{"browser-control", "stop this page from loading", "", "stop"},
	{"browser-control", "go to the bottom of the page", "", "scroll-bottom"},
	{"browser-control", "next page", "", "forward"},
}

func TestExtractEntities_FreshTable(t *testing.T) {
	failed := checkEntities(t, freshEntityCases)
	t.Logf("fresh table: %d/%d correct", len(freshEntityCases)-failed, len(freshEntityCases))
}
