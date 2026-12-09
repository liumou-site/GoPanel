package settings

import (
	"strings"
	"testing"
)

func TestNormalizeStoreMaxVersionTags(t *testing.T) {
	cases := map[int]int{
		-1: DefaultStoreMaxVersionTags,
		0:  DefaultStoreMaxVersionTags,
		1:  1,
		3:  3,
		9:  9,
		10: MaxStoreVersionTags,
		99: MaxStoreVersionTags,
	}
	for input, want := range cases {
		if got := NormalizeStoreMaxVersionTags(input); got != want {
			t.Errorf("NormalizeStoreMaxVersionTags(%d) = %d, want %d", input, got, want)
		}
	}
}

func TestNormalizeStoreHubTagPriority(t *testing.T) {
	cases := map[string]string{
		``:               DefaultStoreHubTagPriority,
		`  `:             DefaultStoreHubTagPriority,
		`unknown`:        DefaultStoreHubTagPriority,
		`mirror_first`:   StoreHubTagPriorityMirrorFirst,
		`MIRROR_FIRST`:   StoreHubTagPriorityMirrorFirst,
		` mirror_only  `: StoreHubTagPriorityMirrorOnly,
		`direct_first`:   StoreHubTagPriorityDirectFirst,
		`Direct_First`:   StoreHubTagPriorityDirectFirst,
		`mirror-only`:    DefaultStoreHubTagPriority, // 未定义写法按默认，不落库怪值
	}
	for input, want := range cases {
		if got := NormalizeStoreHubTagPriority(input); strings.Compare(got, want) != 0 {
			t.Errorf("NormalizeStoreHubTagPriority(%q) = %q, want %q", input, got, want)
		}
	}
}
