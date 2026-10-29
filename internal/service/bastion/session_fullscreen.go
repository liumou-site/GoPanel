// session_fullscreen.go 全屏程序（vim / less / top）状态跟踪。
//
// 为什么需要它：命令提取按输入流切行，而全屏程序里每一次按键都不是
// 「一条命令」。若不识别，用户在 vim 里输入 `dd` 会被当成命令记进审计，
// 拦截更会把编辑器用坏。识别依据是终端输出里的 DEC 私有模式切换序列：
// 进入（`\x1b[?1049h` / `\x1b[?47h`）与退出（对应 `...l`）。
package bastion

import "bytes"

// 全屏模式切换标记（ALT screen / DECSCREEN）
var (
	// fullScreenEnter 进入备用屏幕的序列（vi/vim/less/top 都走这条）
	fullScreenEnter = [][]byte{[]byte("\x1b[?1049h"), []byte("\x1b[?47h"), []byte("\x1b[?1047h")}
	// fullScreenExit 退出备用屏幕的序列
	fullScreenExit = [][]byte{[]byte("\x1b[?1049l"), []byte("\x1b[?47l"), []byte("\x1b[?1047l")}
)

// FullScreen 当前是否处于全屏程序界面。
func (s *LiveSession) FullScreen() bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.fullScreen
}

// trackScreenMode 依据输出片段更新全屏状态。
//
// 「廉价判断 → 整体加锁读改写」是刻意的：大多数输出帧不含模式切换，
// 先做一次 bytes.Contains 就能挡掉，不必为每帧输出付锁开销。
func (s *LiveSession) trackScreenMode(frame []byte) {
	if !bytes.Contains(frame, []byte("\x1b[?")) {
		return
	}
	s.mu.Lock()
	s.fullScreen, _ = scanScreenMode(frame, s.fullScreen)
	s.mu.Unlock()
}

// scanScreenMode 扫描一帧输出，返回（新的全屏状态, 是否有变化）。
func scanScreenMode(frame []byte, current bool) (bool, bool) {
	mode := current
	changed := false
	for i := 0; i < len(frame); i++ {
		if next, ok := matchAny(frame[i:], fullScreenEnter); ok {
			mode, changed = true, true
			i += next - 1
			continue
		}
		if next, ok := matchAny(frame[i:], fullScreenExit); ok {
			mode, changed = false, true
			i += next - 1
		}
	}
	return mode, changed
}

// matchAny 命中任一标记时返回其长度。
func matchAny(frame []byte, marks [][]byte) (int, bool) {
	for _, m := range marks {
		if bytes.HasPrefix(frame, m) {
			return len(m), true
		}
	}
	return 0, false
}
