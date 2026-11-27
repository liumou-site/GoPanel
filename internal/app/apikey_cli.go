// apikey_cli.go 根命令 gopanel apikey 的薄封装。
//
// 实现在 internal/apikeycli：那个包只依赖 config / store / apikey service，
// 不牵入 app 的整棵依赖树，cmd/apikey 可以编出一个干净的小二进制
// （根二进制的依赖 cnb.cool/liuyi178/library/gcs 在 init 阶段会往 stdout
// 打一行配置回显，会污染 `apikey --json | jq`）。
package app

import (
	"cnb.cool/liumou178/GoPanel/internal/apikeycli"
)

// APIKeyCommandName 根命令名（main() 在常规参数解析前拦截）。
const APIKeyCommandName = apikeycli.CommandName

// RunAPIKeyCommand 执行 apikey 子命令并返回进程退出码。
func RunAPIKeyCommand(args []string) int { return apikeycli.Run(args) }
