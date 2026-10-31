import { useEffect, useState } from "react";
import { useNavigate, useSearchParams } from "react-router-dom";
import {
  Alert,
  Button,
  Card,
  Checkbox,
  Form,
  Input,
  Typography,
  message,
} from "antd";
import { LockOutlined, UserOutlined } from "@ant-design/icons";
import { useAuth } from "@/context/AuthContext";
import { getEntranceSegment, isLoginRoute } from "@/api/client";
import { encryptPassword } from "@/utils/sm2";
import { reportError } from "@/utils/error";
import { captchaImageSrc, useCaptcha } from "@/hooks/useCaptcha";
import {
  loginBackgroundStyle,
  useLoginBackgroundAvailable,
  useLoginOptions,
} from "@/hooks/useLogin";
import BackgroundLayer from "@/components/BackgroundLayer";
import EntranceBlocked from "./components/EntranceBlocked";
import LoginCaptchaField from "./components/LoginCaptchaField";
import OAuthButtons from "./components/OAuthButtons";

export default function Login() {
  const [searchParams] = useSearchParams();
  const [form] = Form.useForm();
  const { login, setCaptchaIdent, backendHint, safeEntryEnabled, token } =
    useAuth();
  const navigate = useNavigate();
  const [loading, setLoading] = useState(false);
  // 登录成功后待跳转目标：先记录，等 token 提交后由 useEffect 统一跳转
  const [postLoginTarget, setPostLoginTarget] = useState<string | null>(null);
  // 安全入口已启用但当前地址没有随机入口段：不渲染登录表单，直接给出拦截引导
  const entranceBlocked = safeEntryEnabled && !getEntranceSegment();
  const { captcha, captchaError, refresh, setCaptchaError, captchaTs } =
    useCaptcha(setCaptchaIdent, entranceBlocked);
  const { sm2Key, oauthProviders, loginBg } = useLoginOptions(entranceBlocked);
  // 背景图加载成功才应用（外链失效时回退内置光斑背景，不叠加孤立遮罩）
  const loginBgReady = useLoginBackgroundAvailable(loginBg);

  const onFinish = async (values: {
    user: string;
    pass: string;
    code: string;
    remember?: boolean;
  }) => {
    if (!sm2Key) {
      // 客户端前置状态检查：公钥未就绪（加载失败的详细原因已在获取时提示）
      message.error("加密公钥未加载");
      return;
    }
    setLoading(true);
    try {
      const encryptedPass = encryptPassword(
        values.pass,
        sm2Key.publicKey,
        sm2Key.envKey,
      );
      await login(values.user, encryptedPass, captcha?.captchaID, values.code);
      // 不在此处直接跳转：login() 刚 setTokenState，React 尚未提交新 token。
      // 此前用 window.location.hash 同步切路由，hashchange 可能抢在 React
      // 提交 token 之前触发，EntryGuard 读到旧的空 token 又把我们弹回登录页，
      // 表现为「登录成功却停在登录页，需手动改 URL 重新访问」。
      // 改为只记录目标，待 token 提交后由下方 useEffect 统一 navigate。
      const redirect = searchParams.get("redirect");
      const target = redirect
        ? decodeURIComponent(redirect)
        : "/dashboard/index";
      // 历史缺陷会留下「redirect 里还套着登录页」的多层嵌套地址；指向登录页的
      // 目标一律丢弃回首页，否则登录成功后又被送回登录页（同上表现）
      setPostLoginTarget(isLoginRoute(target) ? "/dashboard/index" : target);
    } catch (e) {
      // 登录失败必须给出明确提示（验证码错误 / 用户名或密码错误 /
      // 账号已被禁用 / IP 已被锁定，文案取自后端 message）
      message.error(reportError(e) || "登录失败");
      // 验证码已随失败作废：刷新图片并清空验证码输入，避免用户重复输入旧码
      form.setFieldValue("code", "");
      refresh();
    } finally {
      setLoading(false);
    }
  };

  const handleOAuthLogin = (provider: { url: string }) => {
    window.location.href = `/api${provider.url}`;
  };

  // 登录成功且 token 已提交后再跳转。此时 EntryGuard 必然读到新 token，
  // 彻底消除「React 提交状态 vs hashchange」的竞态。
  useEffect(() => {
    if (token && postLoginTarget) {
      navigate(postLoginTarget, { replace: true });
    }
  }, [token, postLoginTarget, navigate]);

  if (entranceBlocked) {
    // 拦截页同样渲染自定义登录背景（后台已配置并启用时）
    return <EntranceBlocked loginBg={loginBg} bgReady={loginBgReady} />;
  }

  return (
    <div
      className="gpt-auth-shell"
      style={loginBgReady ? loginBackgroundStyle(loginBg) : undefined}
    >
      <BackgroundLayer />
      <Card className="gpt-auth-card glass glass-sheen">
        <div className="gpt-auth-logo">
          <img
            className="gpt-auth-logo-icon"
            src="/logo.png"
            alt="GoPanel"
            width={60}
            height={60}
          />
          <div style={{ textAlign: "center" }}>
            <div className="gpt-auth-title">GoPanel 管理面板</div>
            <div className="gpt-auth-subtitle">账号登录</div>
          </div>
        </div>
        {backendHint && (
          <Alert
            type="warning"
            showIcon
            style={{ marginBottom: 16 }}
            message="后端服务不可用"
            description={backendHint}
          />
        )}
        <Form
          name="login"
          form={form}
          onFinish={onFinish}
          autoComplete="off"
          size="large"
        >
          <Form.Item
            name="user"
            rules={[{ required: true, message: "请输入用户名" }]}
          >
            <Input prefix={<UserOutlined />} placeholder="用户名" autoFocus />
          </Form.Item>
          <Form.Item
            name="pass"
            rules={[{ required: true, message: "请输入密码" }]}
          >
            <Input.Password prefix={<LockOutlined />} placeholder="密码" />
          </Form.Item>
          <LoginCaptchaField
            imgSrc={captchaImageSrc(captcha, captchaTs)}
            error={captchaError}
            onRefresh={refresh}
            onImgError={() => setCaptchaError("验证码图片加载失败，点击重试")}
          />
          <Form.Item name="remember" valuePropName="checked">
            <Checkbox>记住登录</Checkbox>
          </Form.Item>
          <Form.Item>
            <Button type="primary" htmlType="submit" block loading={loading}>
              登录
            </Button>
          </Form.Item>
        </Form>
        <OAuthButtons providers={oauthProviders} onLogin={handleOAuthLogin} />
        <div style={{ textAlign: "center", marginTop: 16 }}>
          <Typography.Text type="secondary" style={{ fontSize: 12 }}>
            © {new Date().getFullYear()} GoPanel
          </Typography.Text>
        </div>
      </Card>
    </div>
  );
}
