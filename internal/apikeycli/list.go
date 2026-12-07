// list.go `apikey list` 子命令。
package apikeycli

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"text/tabwriter"
	"time"

	apikeysvc "cnb.cool/liumou178/GoPanel/internal/service/apikey"
)

// runAPIKeyList 执行 list 子命令。
func runAPIKeyList(args []string) int {
	fs, confFlag := newAPIKeyFlagSet("apikey list")
	asJSON := fs.Bool("json", false, "以 JSON 输出")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if fs.NArg() > 0 {
		_, _ = fmt.Fprintf(os.Stderr, "多余的参数：%s\n", strings.Join(fs.Args(), " "))
		return 2
	}

	db, code := openAPIKeyDB(*confFlag, "查询")
	if db == nil {
		return code
	}
	defer closeAPIKeyDB(db)

	keys := apikeysvc.List()
	if *asJSON {
		if keys == nil {
			keys = []apikeysvc.Key{}
		}
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		if err := enc.Encode(keys); err != nil {
			_, _ = fmt.Fprintf(os.Stderr, "输出 JSON 失败：%v\n", err)
			return 1
		}
		return 0
	}
	if len(keys) == 0 {
		_, _ = fmt.Fprintln(os.Stdout, "暂无 API Key。用 GoPanel apikey create 新建。")
		return 0
	}
	_, _ = fmt.Fprintf(os.Stdout, "API Key 功能：%s（共 %d 个）\n\n", enabledText(apikeysvc.Enabled()), len(keys))
	tw := tabwriter.NewWriter(os.Stdout, 0, 4, 2, ' ', 0)
	_, _ = fmt.Fprintln(tw, "ID\t名称\t状态\t权限\t白名单\t创建时间\t备注")
	for _, k := range keys {
		_, _ = fmt.Fprintf(tw, "%s\t%s\t%s\t%s\t%s\t%s\t%s\n",
			k.ID, k.Name, enabledText(k.Enabled), formatPermissions(k.Permissions),
			strings.Join(k.Whitelist, ","), time.Unix(k.CreatedAt, 0).Format("2006-01-02 15:04"), k.Remark)
	}
	_ = tw.Flush()
	return 0
}
