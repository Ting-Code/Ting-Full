import { Card, Descriptions, Space, Tag, Typography } from 'antd';
import { useMe } from '../../auth/useMe';

export default function DashboardPage() {
  const { data: me } = useMe();
  if (!me) {
    return null;
  }
  const isSuperAdmin = me.permissions.includes('*');

  return (
    <Space orientation="vertical" size={16} style={{ width: '100%' }}>
      <Card>
        <Typography.Title level={4} style={{ marginTop: 0 }}>
          你好，{me.user.nickname}
        </Typography.Title>
        <Typography.Text type="secondary">
          左侧菜单由后端按你的角色下发，按钮按权限码显示。
        </Typography.Text>
      </Card>
      <Card title="当前登录">
        <Descriptions column={1}>
          <Descriptions.Item label="用户名">{me.user.username}</Descriptions.Item>
          <Descriptions.Item label="角色">
            {me.roles.map((role) => (
              <Tag key={role}>{role}</Tag>
            ))}
          </Descriptions.Item>
          <Descriptions.Item label="权限">
            {isSuperAdmin ? (
              <Tag color="gold">超级管理员（全部权限）</Tag>
            ) : (
              `${me.permissions.length} 个权限码`
            )}
          </Descriptions.Item>
        </Descriptions>
      </Card>
    </Space>
  );
}
