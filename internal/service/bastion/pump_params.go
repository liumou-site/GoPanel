// pump_params.go 终端双泵的入参聚合。
//
// 从 terminal_pump.go 独立成文件的原因：gvt 门禁限制单函数最多 4 个参数，
// 而泵的输入天然是「一条连接 + 一个 SSH 会话 + 一个运行态对象」三件套，
// 拆成散参数必然超限。聚成结构体后调用点也更难把参数顺序接错
// （这些参数类型相近，顺序错位编译器不报错，只有跑起来才暴露）。
package bastion

import (
	"io"
	"net/http"

	"github.com/gorilla/websocket"
	"golang.org/x/crypto/ssh"
)

// terminalPumpParams 一次终端桥接所需的全部对象。
type terminalPumpParams struct {
	Req     *http.Request      // 发起终端请求（其 Context 结束视为会话结束）
	WS      *websocket.Conn    // 已升级的浏览器 WebSocket 连接
	Session *ssh.Session       // 已启动 Shell 的 SSH 会话
	Stdin   io.WriteCloser     // 写入端（喂给远端 Shell）
	Stdout  io.Reader          // 读取端（远端 Shell 输出）
	Live    *LiveSession       // 运行态对象（录制 / 旁观 / 关闭信号）
	Closed  *sessionCloseState // 会话结束状态（泵内标记、调用方收尾读）
}

// wsInputParams 浏览器输入泵所需对象（双泵参数的子集）。
type wsInputParams struct {
	WS      *websocket.Conn // 浏览器 WebSocket 连接
	Stdin   io.WriteCloser  // 写入端（喂给远端 Shell）
	Session *ssh.Session    // SSH 会话（处理 resize 消息）
	Live    *LiveSession    // 运行态对象（活跃时间 / 尺寸同步）
	Writer  *wsWriter       // 回写通道（拦截提示与输出泵共享，串行化写）
	Guard   *CommandGuard   // 敏感命令守卫（命中即拦截）
	Done    chan<- struct{} // 泵退出通知（关闭即代表输入侧结束）
}
