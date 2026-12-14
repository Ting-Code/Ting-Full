import { PlusOutlined } from '@ant-design/icons';
import {
  deptApi,
  PERMS,
  roleApi,
  userApi,
  type DeptNode,
  type Status,
  type UserCreateRequest,
  type UserView,
} from '@app/shared';
import { keepPreviousData, useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import {
  App,
  Button,
  Card,
  Col,
  Form,
  Input,
  Modal,
  Radio,
  Row,
  Select,
  Space,
  Spin,
  Table,
  Tag,
  Tree,
  TreeSelect,
  type TableColumnsType,
} from 'antd';
import { useMemo, useState } from 'react';
import { useMe, usePermission } from '../../../auth/useMe';
import StatusTag, { STATUS_OPTIONS } from '../../../components/StatusTag';
import { formatDateTime } from '../../../lib/format';

type Filters = { keyword?: string; status?: Status };

interface DeptTreeNode {
  key: string;
  title: string;
  children: DeptTreeNode[];
}

function toDeptTreeData(nodes: DeptNode[]): DeptTreeNode[] {
  return nodes.map((node) => ({
    key: node.id,
    title: node.name,
    children: toDeptTreeData(node.children),
  }));
}

const PASSWORD_RULE = {
  pattern: /^(?=.*[A-Za-z])(?=.*\d).{8,64}$/,
  message: '密码 8-64 位，至少包含字母和数字',
};

export default function UserPage() {
  const can = usePermission();
  const { data: me } = useMe();
  const queryClient = useQueryClient();
  const { message, modal } = App.useApp();
  const [searchForm] = Form.useForm<Filters>();
  const [filters, setFilters] = useState<Filters>({});
  const [deptId, setDeptId] = useState<string>();
  const [paging, setPaging] = useState({ pageNum: 1, pageSize: 10 });
  const [editingId, setEditingId] = useState<string | 'new' | null>(null);
  const [resetting, setResetting] = useState<UserView | null>(null);

  const depts = useQuery({ queryKey: ['system', 'depts', {}], queryFn: () => deptApi.tree() });
  const deptTreeData = useMemo(() => toDeptTreeData(depts.data ?? []), [depts.data]);
  const { data, isFetching } = useQuery({
    queryKey: ['system', 'users', filters, deptId, paging],
    queryFn: () => userApi.page({ ...filters, deptId, ...paging }),
    placeholderData: keepPreviousData,
  });

  const refresh = () => queryClient.invalidateQueries({ queryKey: ['system', 'users'] });

  const remove = useMutation({
    mutationFn: userApi.remove,
    onSuccess: () => {
      message.success('已删除');
      refresh();
    },
    onError: (error) => message.error(error.message),
  });

  const meIsSuperAdmin = me?.permissions.includes('*') ?? false;
  /** 超级管理员只能由超级管理员改；不能删自己和超级管理员 */
  const canEditRow = (row: UserView) => !row.superAdmin || meIsSuperAdmin;
  const canDeleteRow = (row: UserView) => !row.superAdmin && row.id !== me?.user.id;

  const columns: TableColumnsType<UserView> = [
    {
      title: '用户名',
      dataIndex: 'username',
      render: (v, row) => (
        <Space>
          {v}
          {row.superAdmin && <Tag color="gold">超管</Tag>}
        </Space>
      ),
    },
    { title: '显示名', dataIndex: 'nickname' },
    { title: '部门', dataIndex: 'deptName', render: (v) => v || '-' },
    {
      title: '角色',
      dataIndex: 'roleNames',
      render: (names: string[]) => (names.length ? names.map((n) => <Tag key={n}>{n}</Tag>) : '-'),
    },
    { title: '邮箱', dataIndex: 'email', render: (v) => v || '-' },
    { title: '状态', dataIndex: 'status', width: 80, render: (v) => <StatusTag status={v} /> },
    { title: '最后登录', dataIndex: 'lastLoginAt', width: 170, render: formatDateTime },
  ];
  if (can(PERMS.user.update) || can(PERMS.user.resetPassword) || can(PERMS.user.delete)) {
    columns.push({
      title: '操作',
      width: 200,
      fixed: 'right',
      render: (_, row) => (
        <Space size={0}>
          {can(PERMS.user.update) && canEditRow(row) && (
            <Button type="link" size="small" onClick={() => setEditingId(row.id)}>
              编辑
            </Button>
          )}
          {can(PERMS.user.resetPassword) && canEditRow(row) && (
            <Button type="link" size="small" onClick={() => setResetting(row)}>
              重置密码
            </Button>
          )}
          {can(PERMS.user.delete) && canDeleteRow(row) && (
            <Button
              type="link"
              size="small"
              danger
              onClick={() =>
                modal.confirm({
                  title: `删除用户「${row.nickname}」？`,
                  content: '删除后该用户立即下线，用户名不能再被使用。',
                  okButtonProps: { danger: true },
                  onOk: () => remove.mutateAsync(row.id),
                })
              }
            >
              删除
            </Button>
          )}
        </Space>
      ),
    });
  }

  return (
    <Row gutter={16}>
      <Col xs={24} md={6} xl={5}>
        <Card title="部门" styles={{ body: { padding: 12 } }}>
          {depts.data ? (
            <Tree
              blockNode
              defaultExpandAll
              treeData={deptTreeData}
              selectedKeys={deptId ? [deptId] : []}
              onSelect={(keys) => {
                setDeptId(keys.length ? String(keys[0]) : undefined);
                setPaging((p) => ({ ...p, pageNum: 1 }));
              }}
            />
          ) : (
            <Spin />
          )}
        </Card>
      </Col>
      <Col xs={24} md={18} xl={19}>
        <Card>
          <Form
            form={searchForm}
            layout="inline"
            onFinish={(values) => {
              setFilters(values);
              setPaging((p) => ({ ...p, pageNum: 1 }));
            }}
            style={{ marginBottom: 16, rowGap: 8 }}
          >
            <Form.Item name="keyword" label="关键词">
              <Input allowClear placeholder="用户名、显示名、邮箱" />
            </Form.Item>
            <Form.Item name="status" label="状态">
              <Select
                allowClear
                options={STATUS_OPTIONS}
                style={{ width: 120 }}
                placeholder="全部"
              />
            </Form.Item>
            <Form.Item>
              <Space>
                <Button type="primary" htmlType="submit">
                  查询
                </Button>
                <Button
                  onClick={() => {
                    searchForm.resetFields();
                    setFilters({});
                    setDeptId(undefined);
                    setPaging((p) => ({ ...p, pageNum: 1 }));
                  }}
                >
                  重置
                </Button>
              </Space>
            </Form.Item>
            <Form.Item style={{ marginLeft: 'auto', marginInlineEnd: 0 }}>
              {can(PERMS.user.create) && (
                <Button type="primary" icon={<PlusOutlined />} onClick={() => setEditingId('new')}>
                  新增用户
                </Button>
              )}
            </Form.Item>
          </Form>

          <Table
            rowKey="id"
            loading={isFetching}
            columns={columns}
            dataSource={data?.records}
            scroll={{ x: 1000 }}
            pagination={{
              current: paging.pageNum,
              pageSize: paging.pageSize,
              total: data?.total,
              showSizeChanger: true,
              showTotal: (total) => `共 ${total} 条`,
              onChange: (pageNum, pageSize) => setPaging({ pageNum, pageSize }),
            }}
          />
        </Card>
      </Col>

      {editingId && (
        <UserFormModal
          userId={editingId === 'new' ? undefined : editingId}
          onClose={() => setEditingId(null)}
          onSaved={() => {
            setEditingId(null);
            refresh();
          }}
        />
      )}
      {resetting && <ResetPasswordModal user={resetting} onClose={() => setResetting(null)} />}
    </Row>
  );
}

function UserFormModal({
  userId,
  onClose,
  onSaved,
}: {
  userId?: string;
  onClose: () => void;
  onSaved: () => void;
}) {
  const { message } = App.useApp();
  const [form] = Form.useForm<UserCreateRequest>();
  const detail = useQuery({
    queryKey: ['system', 'users', 'detail', userId],
    queryFn: () => userApi.detail(userId!),
    enabled: !!userId,
    gcTime: 0,
  });
  const scopedDepts = useQuery({
    queryKey: ['system', 'depts', { scoped: true }],
    queryFn: () => deptApi.tree({ scoped: true }),
  });
  const roles = useQuery({ queryKey: ['system', 'roles', 'options'], queryFn: roleApi.options });
  const roleOptions = useMemo(
    () => (roles.data ?? []).map((r) => ({ label: r.name, value: r.id })),
    [roles.data],
  );

  const save = useMutation({
    mutationFn: async (values: UserCreateRequest) => {
      const body = { ...values, roleIds: values.roleIds ?? [] };
      if (userId) {
        await userApi.update(userId, body);
      } else {
        await userApi.create(body);
      }
    },
    onSuccess: () => {
      message.success('已保存');
      onSaved();
    },
    onError: (error) => message.error(error.message),
  });

  const loading = !!userId && !detail.data;
  const user = detail.data;

  return (
    <Modal
      open
      width={640}
      title={userId ? '编辑用户' : '新增用户'}
      onCancel={onClose}
      onOk={() => form.submit()}
      okButtonProps={{ disabled: loading }}
      confirmLoading={save.isPending}
      destroyOnHidden
    >
      {loading ? (
        <Spin style={{ display: 'block', padding: 48 }} />
      ) : (
        <Form
          form={form}
          layout="vertical"
          initialValues={
            user
              ? {
                  username: user.username,
                  nickname: user.nickname,
                  email: user.email ?? undefined,
                  phone: user.phone ?? undefined,
                  deptId: user.deptId ?? undefined,
                  status: user.status,
                  roleIds: user.roleIds,
                  remark: user.remark ?? undefined,
                }
              : { status: 1, roleIds: [] }
          }
          onFinish={(values) => save.mutate(values)}
        >
          <Row gutter={16}>
            <Col span={12}>
              <Form.Item
                name="username"
                label="用户名"
                rules={[
                  { required: true, message: '请输入用户名' },
                  { pattern: /^[a-zA-Z][a-zA-Z0-9_.-]{2,31}$/, message: '3-32 位，字母开头' },
                ]}
              >
                <Input disabled={!!userId} autoComplete="off" />
              </Form.Item>
            </Col>
            <Col span={12}>
              <Form.Item
                name="nickname"
                label="显示名"
                rules={[{ required: true, message: '请输入显示名' }]}
              >
                <Input maxLength={64} />
              </Form.Item>
            </Col>
            {!userId && (
              <Col span={12}>
                <Form.Item
                  name="password"
                  label="初始密码"
                  rules={[{ required: true, message: '请输入初始密码' }, PASSWORD_RULE]}
                >
                  <Input.Password autoComplete="new-password" />
                </Form.Item>
              </Col>
            )}
            <Col span={12}>
              <Form.Item name="deptId" label="部门">
                <TreeSelect
                  allowClear
                  treeDefaultExpandAll
                  fieldNames={{ label: 'name', value: 'id', children: 'children' }}
                  treeData={scopedDepts.data ?? []}
                  loading={scopedDepts.isPending}
                />
              </Form.Item>
            </Col>
            <Col span={userId ? 12 : 24}>
              <Form.Item name="roleIds" label="角色">
                <Select
                  mode="multiple"
                  allowClear
                  options={roleOptions}
                  loading={roles.isPending}
                />
              </Form.Item>
            </Col>
            <Col span={12}>
              <Form.Item
                name="email"
                label="邮箱"
                rules={[{ type: 'email', message: '邮箱格式不正确' }]}
              >
                <Input maxLength={128} />
              </Form.Item>
            </Col>
            <Col span={12}>
              <Form.Item name="phone" label="手机号">
                <Input maxLength={32} />
              </Form.Item>
            </Col>
            <Col span={12}>
              <Form.Item name="status" label="状态">
                <Radio.Group options={STATUS_OPTIONS} disabled={user?.superAdmin} />
              </Form.Item>
            </Col>
            <Col span={24}>
              <Form.Item name="remark" label="备注">
                <Input.TextArea maxLength={255} rows={2} />
              </Form.Item>
            </Col>
          </Row>
        </Form>
      )}
    </Modal>
  );
}

function ResetPasswordModal({ user, onClose }: { user: UserView; onClose: () => void }) {
  const { message } = App.useApp();
  const [form] = Form.useForm<{ password: string; confirm: string }>();
  const reset = useMutation({
    mutationFn: (password: string) => userApi.resetPassword(user.id, password),
    onSuccess: () => {
      message.success('密码已重置，该用户需重新登录');
      onClose();
    },
    onError: (error) => message.error(error.message),
  });

  return (
    <Modal
      open
      title={`重置「${user.nickname}」的密码`}
      onCancel={onClose}
      onOk={() => form.submit()}
      confirmLoading={reset.isPending}
      destroyOnHidden
    >
      <Form form={form} layout="vertical" onFinish={(values) => reset.mutate(values.password)}>
        <Form.Item
          name="password"
          label="新密码"
          rules={[{ required: true, message: '请输入新密码' }, PASSWORD_RULE]}
        >
          <Input.Password autoComplete="new-password" />
        </Form.Item>
        <Form.Item
          name="confirm"
          label="确认新密码"
          dependencies={['password']}
          rules={[
            { required: true, message: '请再输入一次' },
            ({ getFieldValue }) => ({
              validator: (_, value) =>
                !value || value === getFieldValue('password')
                  ? Promise.resolve()
                  : Promise.reject(new Error('两次输入不一致')),
            }),
          ]}
        >
          <Input.Password autoComplete="new-password" />
        </Form.Item>
      </Form>
    </Modal>
  );
}
