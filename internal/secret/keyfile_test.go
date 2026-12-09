package secret

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// useKeyFileEnv 清空环境变量并把密钥文件指向指定路径，随后重置密钥缓存。
func useKeyFileEnv(t *testing.T, path string) {
	t.Helper()
	t.Setenv(EnvKey, "")
	SetKeyFile(path)
	resetKeys()
	t.Cleanup(func() {
		SetKeyFile(DefaultKeyFile)
		resetKeys()
	})
}

func TestEnsureMasterKeyCreatesAndReusesKeyFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "nested", "master.key")
	useKeyFileEnv(t, path)

	if err := EnsureMasterKey(); err != nil {
		t.Fatalf("初始化主密钥失败: %v", err)
	}
	material, keyID := ActiveKey()
	if len(material) != keyMaterialBytes*2 || strings.Compare(keyID, ``) == 0 {
		t.Fatalf("自动生成的密钥应为 %d 位 hex: %q", keyMaterialBytes*2, material)
	}
	if strings.Compare(keyID, keyIDOf(material)) != 0 {
		t.Fatalf("key id 应为密钥指纹: %q", keyID)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatalf("密钥文件应已生成: %v", err)
	}
	if info.Size() == 0 {
		t.Fatal("密钥文件不应为空")
	}
	if strings.Compare(runtime.GOOS, `windows`) != 0 && info.Mode().Perm() != keyFileMode {
		t.Fatalf("密钥文件权限应为 %o，实际 %o", keyFileMode, info.Mode().Perm())
	}
	// 模拟重启：重新解析应复用同一把密钥
	resetKeys()
	if err := EnsureMasterKey(); err != nil {
		t.Fatalf("重新初始化失败: %v", err)
	}
	if m2, id2 := ActiveKey(); strings.Compare(id2, keyID) != 0 || strings.Compare(m2, material) != 0 {
		t.Fatalf("重启后应复用密钥文件中的密钥: %q/%q", id2, m2)
	}
	if strings.Compare(KeyFilePath(), path) != 0 {
		t.Fatalf("密钥文件路径不正确: %q", KeyFilePath())
	}
}

func TestDefaultKeyFileIsGlobalMasterKey(t *testing.T) {
	if strings.Compare(DefaultKeyFile, `data/master.key`) != 0 {
		t.Fatalf("默认密钥文件应为全局主密钥路径: %q", DefaultKeyFile)
	}
	if strings.Compare(EnvKey, `GOPANEL_BASTION_KEY`) != 0 {
		t.Fatalf("主密钥环境变量名被改动: %q", EnvKey)
	}
}

func TestEnvKeyTakesPriorityOverFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "master.key")
	t.Setenv(EnvKey, "env-master-key")
	SetKeyFile(path)
	resetKeys()
	t.Cleanup(func() {
		SetKeyFile(DefaultKeyFile)
		resetKeys()
	})

	if err := EnsureMasterKey(); err != nil {
		t.Fatalf("初始化失败: %v", err)
	}
	material, keyID := ActiveKey()
	if strings.Compare(material, "env-master-key") != 0 || strings.Compare(keyID, keyIDOf("env-master-key")) != 0 {
		t.Fatalf("环境变量应优先: %q %q", material, keyID)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatal("已配置环境变量时不应生成密钥文件")
	}
}

// 更换密钥文件后，用旧密钥加密的密文必须解密失败（且给出可读错误）。
func TestChangedKeyFileFailsToDecrypt(t *testing.T) {
	dir := t.TempDir()
	pathA := filepath.Join(dir, "a.key")
	pathB := filepath.Join(dir, "b.key")
	useKeyFileEnv(t, pathA)

	if err := EnsureMasterKey(); err != nil {
		t.Fatalf("初始化失败: %v", err)
	}
	stored, err := Encrypt("secret", ContextBastionCredential)
	if err != nil {
		t.Fatalf("加密失败: %v", err)
	}

	// 换成另一把密钥
	if err := os.WriteFile(pathB, []byte("another-master-key-material\n"), keyFileMode); err != nil {
		t.Fatalf("写入第二个密钥文件失败: %v", err)
	}
	SetKeyFile(pathB)
	resetKeys()
	if _, err := Decrypt(stored, ContextBastionCredential); err == nil {
		t.Fatal("更换密钥后应解密失败")
	}
}

func TestEnsureMasterKeyReportsUnwritablePath(t *testing.T) {
	blocked := filepath.Join(t.TempDir(), "blocked")
	if err := os.WriteFile(blocked, []byte("x"), 0o600); err != nil {
		t.Fatalf("准备阻塞文件失败: %v", err)
	}
	// 父路径是普通文件 → 目录创建必然失败
	useKeyFileEnv(t, filepath.Join(blocked, "master.key"))

	if err := EnsureMasterKey(); err == nil {
		t.Fatal("密钥文件不可写时应返回错误")
	}
	if material, keyID := ActiveKey(); strings.Compare(material, ``) != 0 || strings.Compare(keyID, ``) != 0 {
		t.Fatalf("密钥不可用时不应返回密钥: %q %q", material, keyID)
	}
	if _, err := Encrypt("x", ContextBastionCredential); err == nil {
		t.Fatal("密钥不可用时加密应失败")
	}
	// 空内容密钥文件同样应报错
	empty := filepath.Join(t.TempDir(), "empty.key")
	if err := os.WriteFile(empty, []byte("  \n"), keyFileMode); err != nil {
		t.Fatalf("准备空密钥文件失败: %v", err)
	}
	useKeyFileEnv(t, empty)
	if err := EnsureMasterKey(); err == nil || !strings.Contains(err.Error(), `内容为空`) {
		t.Fatalf("空密钥文件应报内容为空: %v", err)
	}
}

func TestRegisterKeySupportsRotation(t *testing.T) {
	useKeyFileEnv(t, filepath.Join(t.TempDir(), "master.key"))
	if err := EnsureMasterKey(); err != nil {
		t.Fatalf("初始化失败: %v", err)
	}
	oldID := RegisterKey("rotated-old-key")
	if strings.Compare(oldID, ``) == 0 {
		t.Fatal("注册密钥应返回 key id")
	}
	if material, ok := KeyMaterial(oldID); !ok || strings.Compare(material, "rotated-old-key") != 0 {
		t.Fatalf("注册的密钥应可查回: %q %v", material, ok)
	}
	if strings.Compare(RegisterKey("   "), ``) != 0 {
		t.Fatal("空密钥不应注册")
	}
	if _, ok := KeyMaterial("nonexistent"); ok {
		t.Fatal("未注册的 key id 不应命中")
	}
}
