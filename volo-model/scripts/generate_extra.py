"""
Generate extra, more varied training phrasings for the Volo intent classifier.

Why: the original templated set (a handful of frames x a handful of sites) scored 71% on unseen
phrasing. This adds many more sentence frames, many more sites and topics, polite/hesitant wrappers
and speech-recognition style (lowercase, no punctuation) so the model learns the *meaning* of the five
intents instead of memorising a few templates:

  search           a question or topic, no site named
  navigate         open a site
  open-and-search  a site AND something to search for on it
  open-and-play    play / listen to media
  browser-control  back, forward, reload, tabs, scroll, zoom, bookmark, print, fullscreen, incognito

Output: data/extra_train.json and data/extra_eval.json (a 10% split used only for picking the best
epoch). Deterministic (fixed seed).

Evaluation hygiene: data/heldout_eval.json and data/heldout2_eval.json are NEVER trained on. This script
drops any generated phrase that equals, or is a near-duplicate (token Jaccard >= 0.7) of, a held-out
phrase. heldout2 was written before this script and deliberately uses sites and sentence frames that do
not appear here (see HELDOUT2_SITES / HELDOUT2_FRAMES below, which are excluded on purpose), so it is the
honest measure of generalisation to unseen sites and phrasings; heldout shares some everyday frames and
sites with this script, so treat its score as less independent.

Usage:  python scripts/generate_extra.py
"""
import json
import random
import re
from pathlib import Path

random.seed(7)
DATA = Path(__file__).resolve().parent.parent / "data"

# Sites deliberately NOT used here because data/heldout2_eval.json tests them:
HELDOUT2_SITES = {"tumblr", "flickr", "goodreads", "rotten tomatoes", "dribbble", "nasa", "zillow", "arxiv",
                  "wikihow", "deezer", "genius", "wolfram alpha", "last fm", "the weather channel", "hulu", "soundcloud"}

SITES = [
    "youtube", "spotify", "github", "reddit", "twitter", "x", "gmail", "netflix", "twitch", "wikipedia",
    "amazon", "ebay", "linkedin", "stack overflow", "hacker news", "google maps", "google drive",
    "google docs", "google calendar", "the bbc", "cnn", "the new york times", "the guardian", "imdb",
    "pinterest", "npm", "pypi", "mdn", "duckduckgo", "bing", "facebook", "instagram", "tiktok",
    "whatsapp web", "slack", "notion", "figma", "trello", "chatgpt", "apple music", "bandcamp", "vimeo",
    "craigslist", "etsy", "walmart", "airbnb", "booking", "tripadvisor", "yelp", "medium", "quora",
    "coursera", "udemy", "khan academy", "espn", "discord", "paypal", "dropbox", "zoom", "outlook",
    "yahoo finance", "product hunt", "dev to", "gitlab", "docker hub", "kaggle", "unsplash", "pexels",
    "steam", "epic games", "disney plus", "prime video", "crunchyroll", "audible", "goodreads app",
]
PERSONAL = ["my inbox", "my email", "my drive", "my notes", "my photos", "my bookmarks", "my account page",
            "my downloads folder", "my playlists", "my feed", "my messages", "my orders"]

# What people search for ON a site (products, topics, how-tos): not music to play.
SITE_QUERIES = [
    "wireless mouse", "standing desk", "python tutorial", "machine learning courses", "espresso machine",
    "running shoes", "react hooks", "vintage cameras", "mechanical keyboards", "noise cancelling headphones",
    "sourdough recipes", "dungeon crawler games", "documentaries about space", "kubernetes tutorial",
    "used cars", "winter jackets", "alan turing", "the french revolution", "roman empire history",
    "rust programming jobs", "product manager jobs", "design systems", "typescript generics", "docker compose",
    "carbon fibre bikes", "board games for two", "cheap flights to lisbon", "hotels in rome", "ramen near me",
    "yoga for beginners", "home workout plans", "data science internships", "open source licenses",
    "laptop stands", "gaming chairs", "usb c hubs", "garden tools", "baby strollers", "camping tents",
    "cast iron pans", "electric guitars", "film cameras", "indie game soundtracks", "stock market basics",
    "climate change news", "election results", "premier league scores", "nba highlights", "tax software",
    "resume templates", "public speaking tips", "spanish lessons", "calculus help", "organic chemistry notes",
    "mortgage rates", "remote work tools", "ergonomic chairs", "3d printers", "smart home devices",
]

# Media to play (music, sounds, podcasts, streams).
MEDIA = [
    "jazz", "lofi hip hop", "classic rock", "ambient sounds", "relaxing piano music", "focus music",
    "workout music", "the latest taylor swift album", "radiohead", "daft punk", "some podcasts about history",
    "rain sounds", "white noise", "deep house", "country music", "90s r and b", "indie folk", "heavy metal",
    "a chill playlist", "study beats", "classical music", "reggae", "salsa", "bossa nova", "my discover weekly",
    "the beatles", "queen", "kendrick lamar", "some upbeat pop", "sleep music", "meditation music",
    "a true crime podcast", "the news podcast", "electronic dance music", "acoustic guitar covers",
    "movie soundtracks", "video game music", "some mellow vibes", "ocean waves", "campfire sounds",
    "top hits from the eighties", "nirvana", "billie eilish", "coldplay", "some opera", "bluegrass",
    "synthpop", "trap beats", "party music", "dinner party jazz", "morning coffee music",
]

# Informational queries with no site named.
TOPICS = [
    "the capital of australia", "the speed of light", "photosynthesis", "the stock market", "black holes",
    "the roman empire", "quantum computing", "the french revolution", "global warming", "the periodic table",
    "the great barrier reef", "machine learning", "the electoral college", "inflation", "the pythagorean theorem",
    "world war two", "the human genome", "renewable energy", "the moon landing", "mount everest",
]
QUESTIONS = [
    "how do i center a div", "what is the capital of australia", "how tall is mount everest",
    "how many calories are in a banana", "who won the world cup in 2018", "when was the eiffel tower built",
    "why do cats purr", "how long does it take to fly to new york", "what causes the northern lights",
    "how do i change a flat tire", "what is the exchange rate for euros to dollars", "how old is the universe",
    "who wrote pride and prejudice", "what is the boiling point of water", "how do vaccines work",
    "what's the weather like in london", "is it going to snow this weekend", "how far is the moon",
    "what does gdp stand for", "how do you say thank you in german", "what year did the berlin wall fall",
    "where is the nearest pharmacy", "how much protein do i need a day", "who is the president of france",
    "what is a good substitute for butter", "how do i boil an egg", "why is the ocean salty",
    "how to tie a bowline knot", "best pizza places in chicago", "cheap hotels in barcelona",
    "recipe for chocolate chip cookies", "symptoms of the flu", "tips for a job interview",
    "how to meditate for beginners", "what to do in paris for a weekend", "convert ten miles to kilometers",
    "define serendipity", "synonyms for happy", "how to get red wine out of carpet", "latest news about the economy",
    "movies similar to inception", "how to start a vegetable garden", "does coffee stunt your growth",
    "how to learn piano quickly", "what time does the sun set today", "fastest land animal",
    "difference between a virus and a bacteria", "how to write a cover letter", "how much is a flight to tokyo",
]

# Prefixes that only make sense in front of a bare imperative ("open youtube" -> "can you open youtube").
REQUEST_PREFIX = ["", "", "", "please ", "can you ", "could you ", "go ahead and ", "just ", "i want to ", "i'd like to ",
                  "i need to ", "i wanna "]
# Fillers that are safe in front of anything.
FILLER_PREFIX = ["", "", "", "", "hey ", "okay ", "um ", "uh ", "so "]
POLITE_SUFFIX = ["", "", "", "", "", "", " please", " for me", " real quick", " now", " thanks"]
IMPERATIVE = {"open", "go", "take", "pull", "bring", "head", "visit", "launch", "load", "show", "navigate", "switch",
              "jump", "get", "check", "search", "look", "find", "browse", "see", "use", "type", "run", "do", "play",
              "put", "start", "queue", "throw", "turn", "stream", "tell", "learn", "read", "google", "scroll", "zoom",
              "reload", "refresh", "close", "bookmark", "print", "reopen", "restore", "duplicate", "mute", "stop",
              "increase", "decrease", "reset", "make", "enter", "exit", "leave", "create", "kill", "shut", "add"}

NAV_FRAMES = [
    "open {s}", "go to {s}", "take me to {s}", "pull up {s}", "bring up {s}", "head over to {s}", "visit {s}",
    "launch {s}", "load {s}", "show me {s}", "navigate to {s}", "switch to {s}", "jump to {s}", "open up {s}",
    "get me to {s}", "check {s}", "{s} please", "just {s}", "open the {s} website", "open the {s} site",
    "go to the {s} homepage", "show me the {s} website", "i want to go to {s}", "i need to check {s}",
    "let me see {s}", "i wanna see {s}", "can you open {s}", "could you take me to {s}", "go on over to {s}",
    "bring me to the {s} page", "take me over to {s}", "load up {s}",
]
OAS_FRAMES = [
    "search {s} for {q}", "look up {q} on {s}", "find {q} on {s}", "{s} {q}", "on {s} look for {q}",
    "open {s} and search for {q}", "go to {s} and look up {q}", "use {s} to find {q}", "check {s} for {q}",
    "over on {s} find {q}", "{s} search {q}", "search for {q} on {s}", "can you find {q} on {s}",
    "browse {s} for {q}", "see what {s} has on {q}", "look on {s} for {q}", "open {s} and find {q}",
    "type {q} into {s}", "show me {q} results on {s}", "{s} for {q}", "find me {q} over on {s}",
    "do a {s} search for {q}", "run a search on {s} for {q}", "i want {q} from {s}", "open {s} then search {q}",
    "go on {s} and search {q}", "{s} look up {q}", "search {q} in {s}", "check {s} to see {q}",
]
PLAY_FRAMES = [
    "play {m}", "play some {m}", "put on {m}", "put on some {m}", "i want to listen to {m}", "i wanna hear {m}",
    "start {m}", "queue up {m}", "let's hear {m}", "throw on {m}", "start playing {m}", "can you play {m}",
    "play me some {m}", "i feel like listening to {m}", "turn on {m}", "stream {m}", "i'd like to hear {m}",
    "play {m} on {s}", "open {s} and play {m}", "open {s} play {m}", "put {m} on {s}", "play {m} on {s} please",
    "go to {s} and play {m}", "start {m} on {s}", "play something like {m}", "let's listen to {m}",
    "queue {m} on {s}", "i want {m} playing", "get {m} going",
]
PLAY_SITES = ["youtube", "spotify", "apple music", "youtube music", "pandora", "bandcamp", "vimeo", "twitch", "tidal", "amazon music"]
SEARCH_FRAMES = [
    "search for {t}", "search {t}", "look up {t}", "find {t}", "google {t}", "tell me about {t}",
    "i want to know about {t}", "what is {t}", "learn about {t}", "find information about {t}",
    "show me results for {t}", "search the web for {t}", "info on {t}", "read about {t}", "what do you know about {t}",
]
CONTROL = {
    "go back": ["go back", "back", "take me back", "go back a page", "go back to the previous page", "previous page",
                "navigate back", "return to the last page", "back one page", "take me back to the previous page",
                "back to where i was"],
    "go forward": ["go forward", "forward", "next page", "navigate forward", "go forward a page", "forward one page"],
    "reload": ["reload", "reload the page", "reload this page", "refresh", "refresh the page", "refresh this page",
               "refresh it", "reload it", "reload the tab", "update the page"],
    "new tab": ["new tab", "open a new tab", "open new tab", "start a new tab", "create a new tab", "another tab",
                "i need a new tab", "open another tab"],
    "close tab": ["close tab", "close this tab", "close the tab", "close the current tab", "shut this tab",
                  "close this page", "kill this tab"],
    "next tab": ["next tab", "switch to the next tab", "go to the next tab", "tab to the right", "right tab"],
    "previous tab": ["previous tab", "last tab", "switch to the previous tab", "go to the previous tab", "tab to the left", "left tab"],
    "scroll": ["scroll down", "scroll up", "page down", "page up", "scroll to the top", "scroll to the bottom",
               "go to the top of the page", "go to the bottom of the page", "scroll down a bit", "scroll up a little",
               "scroll down the page", "scroll all the way up", "go down the page", "move down the page"],
    "zoom": ["zoom in", "zoom out", "zoom in a bit", "zoom out a little", "make it bigger", "make it smaller",
             "increase the zoom", "decrease the zoom", "reset the zoom", "make the page bigger", "make the font larger"],
    "bookmark": ["bookmark this page", "bookmark it", "add a bookmark", "save this page as a bookmark", "bookmark the page",
                 "add this page to my bookmarks"],
    "print": ["print the page", "print it", "print this", "open the print dialog"],
    "fullscreen": ["fullscreen", "go fullscreen", "enter fullscreen", "exit fullscreen", "make it full screen", "leave full screen"],
    "incognito": ["open an incognito window", "new incognito window", "incognito mode", "start private browsing",
                  "open a private tab", "new private window"],
    "reopen": ["reopen the closed tab", "reopen the last tab", "restore the closed tab", "open the tab i closed",
               "undo close tab", "reopen last closed tab"],
    "stop": ["stop loading", "stop", "stop the page", "cancel loading", "stop this page from loading"],
    "duplicate": ["duplicate this tab", "duplicate the tab", "clone this tab", "make a copy of this tab"],
    "find in page": ["find in page", "find on this page", "open find in page"],
    "mute": ["mute this tab", "mute the tab", "unmute this tab", "silence this tab"],
    "home": ["go home", "open my homepage", "go to my home page", "take me to the home page of my browser"],
}


def wrap(text):
    first = text.split(" ", 1)[0]
    prefix = random.choice(REQUEST_PREFIX) if first in IMPERATIVE else ""
    if not prefix:
        prefix = random.choice(FILLER_PREFIX)
    suffix = random.choice(POLITE_SUFFIX)
    if text.endswith("please") or (suffix and text.endswith(suffix.strip())):
        suffix = ""
    return (prefix + text + suffix).strip()


def pick_sites(pool, n):
    return random.sample(pool, min(n, len(pool)))


def gen():
    out = []

    def add(text, intent):
        out.append({"text": re.sub(r"\s+", " ", text.lower()).strip(), "intent": intent, "source": "extra"})

    # navigate: every frame x a sample of sites (plus personal pages)
    for frame in NAV_FRAMES:
        for s in pick_sites(SITES, 14) + pick_sites(PERSONAL, 2):
            add(wrap(frame.format(s=s)), "navigate")
    # open-and-search
    for frame in OAS_FRAMES:
        for _ in range(16):
            add(wrap(frame.format(s=random.choice(SITES), q=random.choice(SITE_QUERIES))), "open-and-search")
    # open-and-play
    for frame in PLAY_FRAMES:
        for _ in range(16):
            add(wrap(frame.format(m=random.choice(MEDIA), s=random.choice(PLAY_SITES))), "open-and-play")
    # search
    for frame in SEARCH_FRAMES:
        for _ in range(14):
            add(wrap(frame.format(t=random.choice(TOPICS))), "search")
    for q in QUESTIONS:
        add(q, "search")
        add(wrap(q), "search")
        add(random.choice(["search for ", "look up ", "google ", "find out "]) + q, "search")
    for q in SITE_QUERIES:  # bare topics with no site are searches
        add(q, "search")
        add(random.choice(["search for ", "look up ", "find ", "google ", "best "]) + q, "search")
    # browser-control (every phrasing, a few polite variants each)
    for phrases in CONTROL.values():
        for p in phrases:
            add(p, "browser-control")
            for _ in range(3):
                add(wrap(p), "browser-control")
    return out


def tokens(t):
    return set(re.findall(r"[a-z0-9']+", t.lower()))


def main():
    held = []
    for name in ("heldout_eval.json", "heldout2_eval.json"):
        held += [x["text"].lower().strip() for x in json.loads((DATA / name).read_text(encoding="utf-8"))]
    held_tok = [tokens(h) for h in held]
    held_set = set(held)

    seen, kept, dropped_held = set(), [], 0
    for ex in gen():
        t = ex["text"]
        if t in seen:
            continue
        seen.add(t)
        tk = tokens(t)
        if t in held_set or any(len(tk & h) / max(1, len(tk | h)) >= 0.7 for h in held_tok):
            dropped_held += 1
            continue
        if any(s in t for s in HELDOUT2_SITES):  # keep heldout2's sites unseen
            dropped_held += 1
            continue
        kept.append(ex)

    random.shuffle(kept)
    n_eval = len(kept) // 10
    ev, tr = kept[:n_eval], kept[n_eval:]
    (DATA / "extra_train.json").write_text(json.dumps(tr, indent=1), encoding="utf-8")
    (DATA / "extra_eval.json").write_text(json.dumps(ev, indent=1), encoding="utf-8")

    from collections import Counter
    print("generated (unique):", len(seen), "| dropped as held-out/near-duplicate/held-out site:", dropped_held)
    print("train", len(tr), dict(Counter(e["intent"] for e in tr)))
    print("eval ", len(ev), dict(Counter(e["intent"] for e in ev)))


if __name__ == "__main__":
    main()
