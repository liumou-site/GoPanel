package service

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	storedata "cnb.cool/liumou178/GoPanel/internal/model/store"
	tasksvc "cnb.cool/liumou178/GoPanel/internal/service/task"
)

// TestStoreInstalledVarMap 安装记录 KEY=VALUE 解析：值含 = 只按首个分隔，
// 注释与空行跳过。
func TestStoreInstalledVarMap(t *testing.T) {
	raw := "PORT=9871\nBASE_URL=http://127.0.0.1:8080/?a=b\n# 注释\n\nMOUNT=/data\n"
	got := storeInstalledVarMap(raw)
	if strings.Compare(got[`PORT`], `9871`) != 0 || strings.Compare(got[`MOUNT`], `/data`) != 0 {
		t.Fatalf("普通键解析异常: %v", got)
	}
	if strings.Compare(got[`BASE_URL`], `http://127.0.0.1:8080/?a=b`) != 0 {
		t.Fatalf("值里的 = 不应被当作分隔符: %q", got[`BASE_URL`])
	}
	if _, ok := got[`# 注释`]; ok {
		t.Fatal("注释行不应进入变量表")
	}
}

// TestStoreUpgradeValuesOnlyDeclaredOptions 只回填应用声明过的选项，
// AI 密钥 / 数据库账密等派生变量不当作普通选项写回。
func TestStoreUpgradeValuesOnlyDeclaredOptions(t *testing.T) {
	spec := &StoreAppSpec{Options: []StoreOption{{Key: `PORT`}, {Key: `MODE`}, {Key: `MISSING`}}}
	installed := &storedata.Installed{
		Vars: "PORT=9871\nMODE=server\nOPENAI_API_KEY=sk-secret\nDB_PASSWORD=pwd\n",
	}
	got := storeUpgradeValues(spec, installed)
	if strings.Compare(got[`PORT`], `9871`) != 0 || strings.Compare(got[`MODE`], `server`) != 0 {
		t.Fatalf("应回填已声明的选项: %v", got)
	}
	if _, ok := got[`OPENAI_API_KEY`]; ok {
		t.Fatal("AI 密钥不应作为普通选项回填")
	}
	if _, ok := got[`DB_PASSWORD`]; ok {
		t.Fatal("数据库密码不应作为普通选项回填")
	}
	if _, ok := got[`MISSING`]; ok {
		t.Fatal("记录里没有的选项不应出现在结果里")
	}
}

// TestStoreUpgradeCustomOptions 枚举外的历史取值要带上 custom 标记，
// 否则必填 / 枚举校验会把用户原来的取值判为非法。
func TestStoreUpgradeCustomOptions(t *testing.T) {
	spec := &StoreAppSpec{Options: []StoreOption{
		{Key: `VERSION`, Type: StoreOptionTypeSelect,
			Options: []StoreOptionChoice{{Value: `5.6`}, {Value: `5.7`}}},
		{Key: `MODE`, Type: StoreOptionTypeSelect,
			Options: []StoreOptionChoice{{Value: `server`}}},
	}}
	got := storeUpgradeCustomOptions(spec, map[string]string{`VERSION`: `8.0`, `MODE`: `server`})
	if len(got) != 1 || strings.Compare(got[0], `VERSION`) != 0 {
		t.Fatalf("只有枚举外的 VERSION 应标记为自定义取值，实际 %v", got)
	}
}

// TestUpgradeStepsKeepMainProgram 一键更新的步骤只做「替换主程序」相关动作：
// 不重复建数据库、不开防火墙、不初始化配置、不建上游。
func TestUpgradeStepsKeepMainProgram(t *testing.T) {
	svc := &StoreService{}
	tc := &storeTaskContext{req: &StoreApplyRequest{Upgrade: true}}

	binaryNames := stepNames(svc.binaryTaskSteps(tc))
	assertStepPresent(t, binaryNames, `下载并替换主程序`, `重启服务`)
	assertStepAbsent(t, binaryNames, `开放防火墙端口`, `下载并解压归档`)

	dockerNames := stepNames(svc.dockerTaskSteps(tc))
	assertStepPresent(t, dockerNames, `预拉取镜像`, `重建容器`, `登记安装记录`)
	assertStepAbsent(t, dockerNames, `关联数据库`, `初始化配置文件`, `创建后端节点与上游`, `开放防火墙端口`)

	packageNames := stepNames(svc.packageTaskSteps(tc))
	assertStepPresent(t, packageNames, `下载新版安装包`, `安装新版包`)
}

// TestUpgradeFetchFailureBeforeMutation 更新必须先完成下载 / 拉取镜像，
// 再落盘配置、准备网络或动现有服务；下载 / 拉取失败时现有应用不受任何影响。
func TestUpgradeFetchFailureBeforeMutation(t *testing.T) {
	svc := &StoreService{}
	tc := &storeTaskContext{req: &StoreApplyRequest{Upgrade: true}}

	dockerNames := stepNames(svc.dockerTaskSteps(tc))
	assertStepBefore(t, dockerNames, `预拉取镜像`, `落盘编排与环境变量文件`)
	assertStepBefore(t, dockerNames, `预拉取镜像`, `准备容器网络`)
	assertStepBefore(t, dockerNames, `预拉取镜像`, `重建容器`)
	assertStepBefore(t, dockerNames, `落盘编排与环境变量文件`, `重建容器`)

	binaryNames := stepNames(svc.binaryTaskSteps(tc))
	assertStepBefore(t, binaryNames, `下载并替换主程序`, `落盘环境变量文件`)
	assertStepBefore(t, binaryNames, `下载并替换主程序`, `配置可执行文件`)
	assertStepBefore(t, binaryNames, `下载并替换主程序`, `写入 systemd 单元`)
	assertStepBefore(t, binaryNames, `下载并替换主程序`, `重启服务`)

	packageNames := stepNames(svc.packageTaskSteps(tc))
	assertStepBefore(t, packageNames, `下载新版安装包`, `安装新版包`)
	assertStepBefore(t, packageNames, `下载新版安装包`, `按原状态恢复服务`)
}

// assertStepBefore 断言 before 步骤排在 after 步骤之前。
func assertStepBefore(t *testing.T, names []string, before, after string) {
	t.Helper()
	bi, ai := -1, -1
	for i, name := range names {
		if strings.Compare(name, before) == 0 && bi < 0 {
			bi = i
		}
		if strings.Compare(name, after) == 0 && ai < 0 {
			ai = i
		}
	}
	if bi < 0 || ai < 0 || bi > ai {
		t.Fatalf("步骤顺序错误：%q 必须先于 %q，实际步骤: %v", before, after, names)
	}
}

// TestInstallStepsUnchanged 非升级路径的步骤集合不受影响（回归保护）
func TestInstallStepsUnchanged(t *testing.T) {
	svc := &StoreService{}
	tc := &storeTaskContext{req: &StoreApplyRequest{}}
	binaryNames := stepNames(svc.binaryTaskSteps(tc))
	assertStepPresent(t, binaryNames, `下载并解压归档`, `开放防火墙端口`)
	assertStepAbsent(t, binaryNames, `下载并替换主程序`, `重启服务`)
}

func stepNames(steps []tasksvc.Step) []string {
	out := make([]string, 0, len(steps))
	for _, step := range steps {
		out = append(out, step.Name)
	}
	return out
}

func assertStepPresent(t *testing.T, names []string, want ...string) {
	t.Helper()
	for _, name := range want {
		found := false
		for _, got := range names {
			if strings.Compare(got, name) == 0 {
				found = true
				break
			}
		}
		if !found {
			t.Fatalf("步骤 %q 缺失，实际步骤: %v", name, names)
		}
	}
}

func assertStepAbsent(t *testing.T, names []string, unwanted ...string) {
	t.Helper()
	for _, name := range unwanted {
		for _, got := range names {
			if strings.Compare(got, name) == 0 {
				t.Fatalf("一键更新不应包含步骤 %q，实际步骤: %v", name, names)
			}
		}
	}
}

// TestStoreBinaryReplaceFile 替换主程序：内容被覆盖、权限恢复可执行、临时文件不残留。
func TestStoreBinaryReplaceFile(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, `new-binary`)
	dst := filepath.Join(dir, `bin`, `app`)
	if err := os.WriteFile(src, []byte(`v2`), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(dst), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(dst, []byte(`v1`), 0o755); err != nil { // #nosec G306 -- 测试构造旧版本可执行文件
		t.Fatal(err)
	}
	if err := storeBinaryReplaceFile(src, dst); err != nil {
		t.Fatalf("替换失败: %v", err)
	}
	data, err := os.ReadFile(dst) // #nosec G304 -- 测试路径
	if err != nil || strings.Compare(string(data), `v2`) != 0 {
		t.Fatalf("主程序内容未替换: %q err=%v", data, err)
	}
	if strings.Compare(runtime.GOOS, `windows`) != 0 {
		info, err := os.Stat(dst)
		if err != nil || info.Mode().Perm()&0o111 == 0 {
			t.Fatalf("替换后应保留可执行权限: %v", info.Mode())
		}
	}
	// 同目录下不应残留临时文件
	entries, err := os.ReadDir(filepath.Dir(dst))
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		if strings.Compare(entry.Name(), `app`) != 0 {
			t.Fatalf("临时文件未清理: %s", entry.Name())
		}
	}
}
