import { CheckOutlined, DesktopOutlined, MoonOutlined, SunOutlined } from '@ant-design/icons';
import { Button, Dropdown, type MenuProps } from 'antd';
import { useTheme, type ThemePref } from './theme';

const labels: Record<ThemePref, string> = { system: '跟随系统', light: '浅色', dark: '暗色' };
const order: ThemePref[] = ['system', 'light', 'dark'];

/** 后台顶部栏的外观切换：跟随系统 / 浅色 / 暗色 */
export default function ThemeSwitch() {
  const { pref, theme, setPref } = useTheme();
  const items: MenuProps['items'] = order.map((key) => ({
    key,
    icon: key === 'system' ? <DesktopOutlined /> : key === 'light' ? <SunOutlined /> : <MoonOutlined />,
    label: labels[key],
    extra: pref === key ? <CheckOutlined style={{ marginInlineStart: 12 }} /> : null,
  }));
  const icon =
    pref === 'system' ? <DesktopOutlined /> : theme === 'dark' ? <MoonOutlined /> : <SunOutlined />;

  return (
    <Dropdown
      menu={{ items, selectable: true, selectedKeys: [pref], onClick: ({ key }) => setPref(key as ThemePref) }}
      placement="bottomRight"
      trigger={['click']}
    >
      <Button type="text" icon={icon} aria-label={`外观：${labels[pref]}`} title={`外观：${labels[pref]}`} />
    </Dropdown>
  );
}
