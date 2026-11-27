// GoPanel-apikey 轻量命令行：只做 API Key 的创建 / 列表，不启动面板。
//
// 单独成二进制的原因：根 GoPanel 依赖的 gcs 库在 init 阶段会向 stdout 打一行
// 配置回显，`--json | jq` 会被污染；这里不引入 app 依赖树，输出干净。
package main

import (
	"os"

	"cnb.cool/liumou178/GoPanel/internal/apikeycli"
)

func main() {
	os.Exit(apikeycli.Run(os.Args[1:]))
}
