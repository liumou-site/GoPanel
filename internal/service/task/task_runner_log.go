// task_runner_log.go 任务执行器的日志写入面：过程输出、覆盖行、尾部窗口。
//
// 从 task_runner.go 拆出（单文件 300 行门禁）：执行流程与日志落盘是两件事，
// 分开后「任务怎么跑」与「日志怎么写」各自能一眼读完。
//
// 三条路径：
//   - Logf：普通过程输出，追加一行；
//   - ReplaceLog：会被后续同名事件覆盖的进度行（镜像分层），走覆盖行协议；
//   - SetResult：对用户有结论的成功摘要，进任务终态通知与前端展示。
//
// 日志本体写**文件**（internal/service/tasklog，<任务ID>_<类型>.task），
// 内存里只留一个尾部窗口：覆盖行改写与任务行的日志兜底片段共用。
package task

import (
	"fmt"
	"strings"
	"time"

	logger "cnb.cool/liumou178/GoPanel/internal/log"

	"go.uber.org/zap"
)

// Logf 追加一条过程日志（自动带时间前缀）。
// 直接追加写任务日志文件：前端读取该文件即可看到实时进度，无需等状态落库。
func (r *Runner) Logf(format string, args ...any) {
	line := time.Now().Format(`15:04:05 `) + fmt.Sprintf(format, args...)
	r.appendLog(line)
}

// ReplaceLog 记录一条会被后续同名事件覆盖的进度行，用于镜像分层拉取：
// 同一层 ID 的进度事件只应显示一次（不然逐层刷屏，几千行里全是 10% / 50%）。
//
// 落地方式：日志是**追加写**的文件，不能回头改中间行，所以每次调用都追加一条
// 「覆盖行」（前缀 + marker + 分隔符 + 内容），由读取端按 marker 折叠 ——
// 同一 marker 只显示最后一次的内容，位置取首次出现处（见 tasklog 读取端）。
//
// 内存尾部窗口里也放同一行（普通形态），供任务行的日志兜底片段使用。
func (r *Runner) ReplaceLog(marker, format string, args ...any) {
	line := time.Now().Format(`15:04:05 `) + fmt.Sprintf(format, args...)
	r.mu.Lock()
	defer r.mu.Unlock()
	r.data.Logs = joinTail(appendTail(&r.tail, line))
	r.writeLog(replaceMarkerPrefix + marker + replaceMarkerSep + line + "\n")
}

// TaskID 任务 ID（步骤内需要按任务 ID 定位产物 / 日志时使用）
func (r *Runner) TaskID() string {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.data.Id
}

// SetArtifactPath 记录任务产物绝对路径（仅服务端下载使用，不向前端返回路径）。
// 任务完成时随终态一起落库，下载接口据此流式返回文件。
func (r *Runner) SetArtifactPath(path string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.data.ArtifactPath = strings.TrimSpace(path)
}

// SetResult 记录成功摘要（如「证书 example.com 有效期至 2027-01-02」）。
//
// 步骤里拿到对用户有意义的结论时调用：任务终态通知与前端进度页都会展示它，
// 比统一的「全部步骤执行成功」更有信息量。
func (r *Runner) SetResult(format string, args ...any) {
	r.mu.Lock()
	defer r.mu.Unlock()
	text := fmt.Sprintf(format, args...)
	if len(text) > 500 {
		text = text[:500]
	}
	r.data.Result = text
}

// appendLog 追加日志：内存尾部窗口 + 文件追加
func (r *Runner) appendLog(line string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.data.Logs = joinTail(appendTail(&r.tail, line))
	r.writeLog(line + "\n")
}

// writeLog 写任务日志文件；失败只告警一次，绝不阻断任务。
// ⚠️ 调用方必须已持 r.mu（内部会读 logBroken 与其它的状态字段）。
func (r *Runner) writeLog(content string) {
	if r.logw.Write(content) {
		return
	}
	if r.logBroken {
		return // 已告警过（或本就不可用），不重复刷屏
	}
	r.logBroken = true
	logger.Warn(`任务日志文件写入失败（任务继续执行，日志仅保留尾部片段）`,
		zap.String(`id`, r.data.Id))
}
