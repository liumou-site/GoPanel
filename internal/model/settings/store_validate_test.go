package settings

import "testing"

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
