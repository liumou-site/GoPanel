// fallback.go 受控目录的兜底推导：未注入时按可执行文件位置与系统约定给出路径。
package pathguard

import (
	"os"
	"path/filepath"
)

// fallbackDir 未注入时的兜底目录：按可执行文件位置推导。
func fallbackDir(name string) string {
	work := executableDir()
	switch name {
	case DirWork:
		return work
	case DirConfig:
		return filepath.Join(work, `config`)
	case DirData:
		return filepath.Join(work, `data`)
	case DirLog:
		return filepath.Join(work, `data`, `logs`)
	case DirNginxConf:
		return filepath.Join(work, `data`, `nginx`)
	case DirOpenRestyConf:
		return filepath.Join(work, `data`, `openresty`)
	case DirCaddyConf:
		return filepath.Join(work, `data`, `caddy`)
	case DirSSL:
		return filepath.Join(work, `data`, `ssl`)
	case DirSSH:
		return filepath.Join(work, `data`, `ssh`)
	case DirVar:
		return filepath.Join(work, `data`, `var`)
	case DirEtc:
		return `/etc`
	case DirProc:
		return `/proc`
	case DirSys:
		return `/sys`
	case DirTmp:
		return os.TempDir()
	case DirRun:
		return `/run`
	default:
		return work
	}
}

// executableDir 可执行文件所在目录（失败时退回当前工作目录）。
func executableDir() string {
	if exe, err := os.Executable(); err == nil {
		if resolved, rerr := filepath.EvalSymlinks(exe); rerr == nil {
			return filepath.Dir(resolved)
		}
		return filepath.Dir(exe)
	}
	if wd, err := os.Getwd(); err == nil {
		return wd
	}
	return `.`
}
