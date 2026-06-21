package reply

import (
	"reflect"
	"testing"
)

func TestSplitReplacesRobotName(t *testing.T) {
	t.Parallel()
	got := Split("菲菲来啦", "猴屁股")
	want := []string{"猴屁股来啦"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("Split = %q, want %q", got, want)
	}
}

func TestSplitEmptyRobotNameKeepsOriginal(t *testing.T) {
	t.Parallel()
	got := Split("菲菲来啦", "")
	want := []string{"菲菲来啦"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("Split = %q, want %q", got, want)
	}
}

func TestSplitStripsFaceTokens(t *testing.T) {
	t.Parallel()
	got := Split("你好{face:123}世界", "")
	want := []string{"你好世界"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("Split = %q, want %q", got, want)
	}
}

func TestSplitOnBr(t *testing.T) {
	t.Parallel()
	got := Split("第一句{br}第二句{br}第三句", "")
	want := []string{"第一句", "第二句", "第三句"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("Split = %q, want %q", got, want)
	}
}

func TestSplitCombined(t *testing.T) {
	t.Parallel()
	got := Split("菲菲你好{br}菲菲再见{face:1}", "花花")
	want := []string{"花花你好", "花花再见"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("Split = %q, want %q", got, want)
	}
}

// TestSplitFaceRegexIsGreedy documents the pre-existing greedy behavior of the
// face-token regex: a face placeholder followed by other brace tokens (like
// "{br}") removes everything between "{face:" and the final "}". This mirrors
// the original splitRobotReply and is preserved deliberately.
func TestSplitFaceRegexIsGreedy(t *testing.T) {
	t.Parallel()
	got := Split("a{face:1}b{br}c", "")
	want := []string{"ac"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("Split = %q, want %q", got, want)
	}
}

func TestSplitNoMarkup(t *testing.T) {
	t.Parallel()
	got := Split("普通文本", "花花")
	want := []string{"普通文本"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("Split = %q, want %q", got, want)
	}
}
