package cors

import (
	"reflect"
	"strings"
	"testing"
)

func TestCleanOrigins(t *testing.T) {
	cases := []struct {
		name string
		in   []string
		want []string
	}{
		{"nil 返回空切片", nil, []string{}},
		{"去空白与空项", []string{"  https://a.example  ", "", "   ", "\thttps://b.example\n"}, []string{"https://a.example", "https://b.example"}},
		{"保留重复项（去重不在本函数职责内）", []string{"https://a", "https://a"}, []string{"https://a", "https://a"}},
		{"保持原有顺序", []string{" c ", "a", " b "}, []string{"c", "a", "b"}},
		{"全为空项", []string{"", "  ", "\t"}, []string{}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := cleanOrigins(tc.in)
			if !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("cleanOrigins(%v) = %v，期望 %v", tc.in, got, tc.want)
			}
		})
	}
}

func TestCleanOriginsDoesNotMutateInput(t *testing.T) {
	in := []string{"  https://a  ", " "}
	cleanOrigins(in)
	if strings.Compare(in[0], "  https://a  ") != 0 || strings.Compare(in[1], " ") != 0 {
		t.Fatalf("cleanOrigins 修改了入参：%v", in)
	}
}
