package intent

import (
	"path/filepath"
	"reflect"
	"testing"
)

func testParser(vocab map[string]int64, maxLen int) *ModelParser {
	return &ModelParser{vocab: vocab, maxLen: maxLen, padID: 0, unkID: 100, clsID: 101, sepID: 102}
}

func TestBasicTokenize(t *testing.T) {
	got := basicTokenize("  Hey, Volo!  open YouTube-music ")
	want := []string{"hey", ",", "volo", "!", "open", "youtube", "-", "music"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v want %v", got, want)
	}
}

func TestWordPieceSplitsIntoSubwords(t *testing.T) {
	mp := testParser(map[string]int64{"play": 1, "##ing": 2, "##er": 3}, 16)
	if got := mp.wordPiece("playing"); !reflect.DeepEqual(got, []int64{1, 2}) {
		t.Fatalf("playing -> %v", got)
	}
	if got := mp.wordPiece("player"); !reflect.DeepEqual(got, []int64{1, 3}) {
		t.Fatalf("player -> %v", got)
	}
}

func TestWordPieceUnknownWord(t *testing.T) {
	mp := testParser(map[string]int64{"play": 1}, 16)
	if got := mp.wordPiece("xyz"); !reflect.DeepEqual(got, []int64{100}) {
		t.Fatalf("xyz -> %v", got)
	}
	// A word with a known prefix but unknown tail is [UNK] as a whole (BERT behavior).
	if got := mp.wordPiece("playxyz"); !reflect.DeepEqual(got, []int64{100}) {
		t.Fatalf("playxyz -> %v", got)
	}
}

func TestTokenizePadsAndMasks(t *testing.T) {
	mp := testParser(map[string]int64{"open": 7, "youtube": 8}, 8)
	ids, mask := mp.tokenize("open YouTube")
	wantIDs := []int64{101, 7, 8, 102, 0, 0, 0, 0}
	wantMask := []int64{1, 1, 1, 1, 0, 0, 0, 0}
	if !reflect.DeepEqual(ids, wantIDs) || !reflect.DeepEqual(mask, wantMask) {
		t.Fatalf("ids=%v mask=%v", ids, mask)
	}
}

func TestTokenizeTruncatesKeepingSep(t *testing.T) {
	mp := testParser(map[string]int64{"a": 5}, 5)
	ids, mask := mp.tokenize("a a a a a a a a")
	if len(ids) != 5 || ids[0] != 101 || ids[4] != 102 || mask[4] != 1 {
		t.Fatalf("ids=%v mask=%v", ids, mask)
	}
}

// Known bert-base-uncased IDs, checked against the real vocab shipped in models/.
func TestTokenizeMatchesBertVocab(t *testing.T) {
	mp := testParser(nil, 8)
	if err := mp.loadVocab(filepath.Join("..", "..", "models", "tokenizer", "vocab.txt")); err != nil {
		t.Skipf("vocab not available: %v", err)
	}
	ids, _ := mp.tokenize("Hello world")
	want := []int64{101, 7592, 2088, 102, 0, 0, 0, 0}
	if !reflect.DeepEqual(ids, want) {
		t.Fatalf("got %v want %v", ids, want)
	}
}

func TestSoftmaxSumsToOne(t *testing.T) {
	p := softmaxF32([]float32{1, 2, 3, 4, 5})
	var sum float32
	for _, v := range p {
		sum += v
	}
	if sum < 0.999 || sum > 1.001 || p[4] <= p[0] {
		t.Fatalf("bad softmax %v", p)
	}
}
