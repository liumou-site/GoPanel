/** 主题设置抽屉：明暗切换 + 文字对比度 + 玻璃透明度 + 布局个性化 */
import {
  Divider,
  Drawer,
  Segmented,
  Slider,
  Space,
  Switch,
  Typography,
} from "antd";
import { useTheme } from "@/context/ThemeContext";
import type { TextContrast } from "@/context/ThemeContext";

export default function SettingDrawer() {
  const {
    isDark,
    toggleTheme,
    settings,
    setSettings,
    settingPanelOpen,
    setSettingPanelOpen,
  } = useTheme();

  return (
    <Drawer
      title="主题设置"
      size={320}
      open={settingPanelOpen}
      onClose={() => setSettingPanelOpen(false)}
      getContainer={false}
      placement="right"
    >
      <Space orientation="vertical" size={20} style={{ width: "100%" }}>
        {/* 明暗主题 */}
        <div>
          <Typography.Text strong>外观主题</Typography.Text>
          <div style={{ marginTop: 8 }}>
            <Segmented
              block
              value={isDark ? "dark" : "light"}
              onChange={(v) => {
                if ((v === "dark") !== isDark) toggleTheme();
              }}
              options={[
                { label: "浅色", value: "light" },
                { label: "深色", value: "dark" },
              ]}
            />
          </div>
        </div>

        <Divider style={{ margin: "4px 0" }} />

        {/* 明亮主题文字对比度 */}
        <div>
          <Typography.Text strong>文字对比度</Typography.Text>
          <div style={{ marginTop: 8, color: "var(--text-2)", fontSize: 12 }}>
            调节浅色主题下正文的清晰程度（柔和更通透，高对比更锐利）
          </div>
          <div style={{ marginTop: 8 }}>
            <Segmented
              block
              value={settings.textContrast}
              onChange={(v) => setSettings({ textContrast: v as TextContrast })}
              options={[
                { label: "柔和", value: "soft" },
                { label: "标准", value: "standard" },
                { label: "高对比", value: "vivid" },
              ]}
            />
          </div>
        </div>

        <Divider style={{ margin: "4px 0" }} />

        {/* 玻璃透明度 */}
        <div>
          <Typography.Text strong>玻璃透明度</Typography.Text>
          <div style={{ marginTop: 8, color: "var(--text-2)", fontSize: 12 }}>
            调节面板背景的透明程度（值越大越不透明）
          </div>
          <Slider
            min={30}
            max={90}
            step={5}
            value={Math.round(settings.glassAlpha * 100)}
            onChange={(v) => setSettings({ glassAlpha: v / 100 })}
            marks={{ 30: "30%", 60: "60%", 90: "90%" }}
          />
        </div>

        <Divider style={{ margin: "4px 0" }} />

        {/* 布局选项 */}
        <div>
          <Typography.Text strong>布局选项</Typography.Text>
          <div style={{ marginTop: 12 }}>
            <Space orientation="vertical" size={12} style={{ width: "100%" }}>
              <div
                style={{
                  display: "flex",
                  justifyContent: "space-between",
                  alignItems: "center",
                }}
              >
                <Typography.Text>显示面包屑</Typography.Text>
                <Switch
                  checked={settings.showBreadcrumb}
                  onChange={(v) => setSettings({ showBreadcrumb: v })}
                />
              </div>
              <div
                style={{
                  display: "flex",
                  justifyContent: "space-between",
                  alignItems: "center",
                }}
              >
                <Typography.Text>显示页脚</Typography.Text>
                <Switch
                  checked={settings.showFooter}
                  onChange={(v) => setSettings({ showFooter: v })}
                />
              </div>
              <div
                style={{
                  display: "flex",
                  justifyContent: "space-between",
                  alignItems: "center",
                }}
              >
                <Typography.Text>侧边栏紧凑模式</Typography.Text>
                <Switch
                  checked={settings.isSidebarCompact}
                  onChange={(v) => setSettings({ isSidebarCompact: v })}
                />
              </div>
            </Space>
          </div>
        </div>
      </Space>
    </Drawer>
  );
}
