// code_test.go 业务错误码的单测：编码约定、描述完整性与错误链行为。
package errors

import (
	"errors"
	"strings"
	"testing"
)

// TestCodeDescribe 每个对外错误码都必须有一句中文描述。
//
// 缺描述时 Describe 会回退成码本身，用户看到「DOCKER.NETWORK.XXX」这种
// 东西会一脸问号 —— 所以这里把「加了码忘了写描述」钉成测试失败。
func TestCodeDescribe(t *testing.T) {
	codes := []ErrorCode{
		CodeInternal, CodeInvalidInput,
		CodeDockerIPv6Disabled, CodeDockerIPv6PoolExhausted,
		CodeDockerSubnetOverlap, CodeDockerSubnetInvalid,
		CodeDockerNetworkNameConflict, CodeDockerNetworkInUse,
		CodeDockerNetworkNotFound, CodeDockerNetworkRecreateFailed,
		CodeDockerDaemonUnavailable,
		CodeDockerVolumeNameConflict, CodeDockerVolumeInUse,
		CodeDockerVolumeNotFound, CodeDockerVolumeDriverUnavailable,
		CodeDockerContainerNameConflict, CodeDockerImageNotFound,
		CodeSiteTargetMissing, CodeSiteTargetNotInstalled,
		CodeSiteTargetNotRunning, CodeSiteTargetNotWritable,
		CodeSiteRootMissing, CodeSiteRootNotMounted, CodeSiteApplyFailed,
		CodeSiteAdvancedInvalid, CodeSiteSslCertRequired,
		CodeSiteUpstreamRequired, CodeSiteUpstreamNoNodes,
		CodeDatabaseContainerNotFound, CodeDatabaseContainerNotRunning,
		CodeDatabaseUnreachable,
		CodeCertDNSAccountRequired, CodeCertDNSAccountNotFound,
		CodeCertDNSAccountDisabled,
	}
	for _, code := range codes {
		desc := code.Describe()
		if strings.Compare(desc, string(code)) == 0 {
			t.Fatalf("错误码 %s 缺少中文描述", code)
		}
		if strings.Compare(desc, ``) == 0 {
			t.Fatalf("错误码 %s 的描述为空", code)
		}
	}
}

// TestCodeNaming 错误码命名规则：全大写下划线分段，至少三段（域.场景.原因）。
func TestCodeNaming(t *testing.T) {
	codes := []ErrorCode{
		CodeDockerIPv6Disabled, CodeDockerIPv6PoolExhausted,
		CodeDockerNetworkInUse, CodeDockerSubnetOverlap,
		CodeDockerContainerNameConflict, CodeDockerImageNotFound,
		CodeSiteTargetMissing, CodeSiteTargetNotWritable,
		CodeSiteRootMissing, CodeSiteRootNotMounted, CodeSiteApplyFailed,
		CodeSiteAdvancedInvalid, CodeSiteSslCertRequired,
		CodeSiteUpstreamRequired, CodeSiteUpstreamNoNodes,
		CodeDatabaseUnreachable, CodeCertDNSAccountDisabled,
	}
	for _, code := range codes {
		text := string(code)
		if strings.Compare(strings.ToUpper(text), text) != 0 {
			t.Fatalf("错误码 %s 应为全大写", code)
		}
		if strings.Count(text, `.`) < 2 {
			t.Fatalf("错误码 %s 应至少三段（域.场景.原因）", code)
		}
	}
}

// TestCodeNamingDomainPrefix 各域错误码前缀与业务模块一致，
// 前端才能按前缀（DOCKER./SITE./DATABASE./CERT.）分支。
func TestCodeNamingDomainPrefix(t *testing.T) {
	prefixes := map[ErrorCode]string{
		CodeDockerNetworkInUse:          `DOCKER.`,
		CodeDockerContainerNameConflict: `DOCKER.`,
		CodeSiteTargetMissing:           `SITE.`,
		CodeSiteRootMissing:             `SITE.`,
		CodeDatabaseUnreachable:         `DATABASE.`,
		CodeCertDNSAccountRequired:      `CERT.`,
	}
	for code, prefix := range prefixes {
		if !strings.HasPrefix(string(code), prefix) {
			t.Fatalf("错误码 %s 应以 %s 开头", code, prefix)
		}
	}
}

// TestErrorIsByCode 同错误码的错误应可用 errors.Is 判定为同类。
func TestErrorIsByCode(t *testing.T) {
	err := Wrap(CodeDockerIPv6PoolExhausted, `地址池用尽`, errors.New(`raw`))
	if !errors.Is(err, &Error{Code: CodeDockerIPv6PoolExhausted}) {
		t.Fatalf("同错误码应判定相等")
	}
	if errors.Is(err, &Error{Code: CodeDockerNetworkInUse}) {
		t.Fatalf("不同错误码不应判定相等")
	}
}

// TestErrorOfAndCause 取码与取因都需可用：排障要原文，前端要码。
func TestErrorOfAndCause(t *testing.T) {
	cause := errors.New(`could not find an available IPv6 address pool`)
	err := Wrap(CodeDockerIPv6PoolExhausted, `地址池用尽，请显式指定子网`, cause)

	if got := CodeOf(err); strings.Compare(string(got), string(CodeDockerIPv6PoolExhausted)) != 0 {
		t.Fatalf("CodeOf = %q", got)
	}
	if !errors.Is(err, cause) {
		t.Fatalf("应能沿链找到引擎原文")
	}
	if strings.Compare(string(CodeOf(errors.New(`plain`))), string(CodeInternal)) != 0 {
		t.Fatalf("未归类错误应回退到 CodeInternal")
	}
	if strings.Compare(string(CodeOf(nil)), ``) != 0 {
		t.Fatalf("nil 应返回空码")
	}
}

// TestErrorFallbackMessage 未给文案时回退到错误码描述，不让码裸奔给用户。
func TestErrorFallbackMessage(t *testing.T) {
	err := New(CodeDockerIPv6Disabled, ``)
	if !strings.Contains(err.Error(), `Docker 未启用 IPv6`) {
		t.Fatalf("空文案应回退到错误码描述: %s", err.Error())
	}
}
