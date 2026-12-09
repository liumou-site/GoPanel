// store_entry_config_test.go 应用配置注册类型与远端描述地址归一化。
package service

import (
	"strings"
	"testing"
)

func TestStoreEntryConfigFile(t *testing.T) {
	tests := []struct {
		name    string
		entry   StoreEntry
		want    string
		wantErr bool
	}{
		{
			name:  `auto 相对路径`,
			entry: StoreEntry{Ident: `demo`, File: `apps/demo.toml`},
			want:  `apps/demo.toml`,
		},
		{
			name:  `auto 缺省按 ident 推断`,
			entry: StoreEntry{Ident: `demo`},
			want:  `demo.toml`,
		},
		{
			name:  `auto 绝对地址`,
			entry: StoreEntry{Ident: `demo`, File: `https://cnb.cool/o/r/-/blob/main/gopanel.toml`},
			want:  `https://cnb.cool/o/r/-/blob/main/gopanel.toml`,
		},
		{
			name:  `store 相对路径`,
			entry: StoreEntry{Ident: `demo`, File: `apps/demo.toml`, ConfigType: `store`},
			want:  `apps/demo.toml`,
		},
		{
			name:    `store 拒绝绝对地址`,
			entry:   StoreEntry{Ident: `demo`, File: `https://cnb.cool/o/r/-/blob/main/gopanel.toml`, ConfigType: `store`},
			wantErr: true,
		},
		{
			name:  `repository 绝对地址`,
			entry: StoreEntry{Ident: `demo`, File: `https://cnb.cool/o/r/-/blob/main/gopanel.toml`, ConfigType: `repository`},
			want:  `https://cnb.cool/o/r/-/blob/main/gopanel.toml`,
		},
		{
			name:    `repository 拒绝相对路径`,
			entry:   StoreEntry{Ident: `demo`, File: `apps/demo.toml`, ConfigType: `repository`},
			wantErr: true,
		},
		{
			name:    `未知类型`,
			entry:   StoreEntry{Ident: `demo`, File: `apps/demo.toml`, ConfigType: `somewhere`},
			wantErr: true,
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := storeEntryConfigFile(tc.entry)
			if tc.wantErr {
				if err == nil || !strings.Contains(err.Error(), `config_type`) {
					t.Fatalf(`期望 config_type 校验错误，得到 %q / %v`, got, err)
				}
				return
			}
			if err != nil || strings.Compare(got, tc.want) != 0 {
				t.Fatalf(`storeEntryConfigFile() = (%q, %v)，期望 %q`, got, err, tc.want)
			}
		})
	}
}

func TestNormalizeStoreConfigURL(t *testing.T) {
	tests := []struct {
		name string
		raw  string
		want string
	}{
		{
			name: `cnb blob 文件页`,
			raw:  `https://cnb.cool/liuyi178/share-go/-/blob/main/gopanel.toml`,
			want: `https://cnb.cool/liuyi178/share-go/-/git/raw/main/gopanel.toml`,
		},
		{
			name: `cnb raw 文件页`,
			raw:  `https://cnb.cool/liuyi178/share-go/-/raw/main/gopanel.toml`,
			want: `https://cnb.cool/liuyi178/share-go/-/git/raw/main/gopanel.toml`,
		},
		{
			name: `cnb 已是 git/raw 不变`,
			raw:  `https://cnb.cool/liuyi178/share-go/-/git/raw/main/gopanel.toml`,
			want: `https://cnb.cool/liuyi178/share-go/-/git/raw/main/gopanel.toml`,
		},
		{
			name: `github blob 文件页`,
			raw:  `https://github.com/owner/repo/blob/main/gopanel.toml`,
			want: `https://raw.githubusercontent.com/owner/repo/main/gopanel.toml`,
		},
		{
			name: `gitlab blob 文件页`,
			raw:  `https://gitlab.com/owner/repo/-/blob/main/gopanel.toml`,
			want: `https://gitlab.com/owner/repo/-/raw/main/gopanel.toml`,
		},
		{
			name: `gitee blob 文件页`,
			raw:  `https://gitee.com/owner/repo/blob/main/gopanel.toml`,
			want: `https://gitee.com/owner/repo/raw/main/gopanel.toml`,
		},
		{
			name: `普通静态直链不变`,
			raw:  `https://example.com/store/gopanel.toml`,
			want: `https://example.com/store/gopanel.toml`,
		},
		{
			name: `非 URL 不变`,
			raw:  `apps/demo.toml`,
			want: `apps/demo.toml`,
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := normalizeStoreConfigURL(tc.raw); strings.Compare(got, tc.want) != 0 {
				t.Fatalf(`normalizeStoreConfigURL(%q) = %q，期望 %q`, tc.raw, got, tc.want)
			}
		})
	}
}
