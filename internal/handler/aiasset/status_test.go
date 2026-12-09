package aiasset

import (
	"strings"
	"testing"

	aiassetdata "cnb.cool/liumou178/GoPanel/internal/model/aiasset"
)

func TestNormalizeKind(t *testing.T) {
	cases := []struct {
		in   string
		want aiassetdata.RefreshKind
	}{
		{string(aiassetdata.RefreshHealth), aiassetdata.RefreshHealth},
		{string(aiassetdata.RefreshQuota), aiassetdata.RefreshQuota},
		{string(aiassetdata.RefreshAll), aiassetdata.RefreshAll},
		{"", aiassetdata.RefreshAll},
		{"unknown", aiassetdata.RefreshAll},
		{"HEALTH", aiassetdata.RefreshAll}, // 严格匹配，不做大小写归一
	}
	for _, tc := range cases {
		if got := normalizeKind(tc.in); strings.Compare(string(got), string(tc.want)) != 0 {
			t.Errorf("normalizeKind(%q) = %q，期望 %q", tc.in, got, tc.want)
		}
	}
}
