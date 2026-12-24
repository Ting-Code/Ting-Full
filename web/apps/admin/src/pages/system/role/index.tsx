import { PlusOutlined } from '@ant-design/icons';
import {
  deptApi,
  menuApi,
  PERMS,
  roleApi,
  type DataScope,
  type DeptNode,
  type MenuView,
  type RoleDetail,
  type RoleSaveRequest,
  type RoleView,
  type Status,
} from '@app/shared';
import { keepPreviousData, useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import {
  App,
  Button,
  Card,
  Form,
  Input,
  InputNumber,
  Modal,
  Radio,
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
import Auth from '../../../auth/Auth';
import { ME_QUERY_KEY, usePermission } from '../../../auth/useMe';
import StatusTag, { STATUS_OPTIONS } from '../../../components/StatusTag';
import { formatDateTime } from '../../../lib/format';
import { collectIds, indexTree } from '../../../lib/tree';

export const DATA_SCOPE_OPTIONS: { label: string; value: DataScope }[] = [
  { label: '全部数据', value: 1 },
  { label: '自定义部门', value: 2 },
  { label: '本部门', value: 3 },
  { label: '本部门及下级', value: 4 },
  { label: '仅本人', value: 5 },
];

const TYPE_LABEL = { D: '目录', M: '页面', B: '按钮' } as const;

type Filters = { keyword?: string; status?: Status };

const BUILTIN_ADMIN_CODE = 'admin';

interface MenuTreeNode {
  key: string;
  title: string;
  children: MenuTreeNode[];
}

function toMenuTreeData(nodes: MenuView[]): MenuTreeNode[] {
  return nodes.map((node) => ({
    key: node.id,
    title: `${node.name}（${TYPE_LABEL[node.type]}）`,
    children: toMenuTreeData(node.children),
  }));
}

export default function RolePage() {
  const can = usePermission();
  const queryClient = useQueryClient();
  const { message, modal } = App.useApp();
  const [searchForm] = Form.useForm<Filters>();
  const [filters, setFilters] = useState<Filters>({});
  const [paging, setPaging] = useState({ pageNum: 1, pageSize: 10 });
  const [editingId, setEditingId] = useState<string | 'new' | null>(null);

  const { data, isFetching } = useQuery({
    queryKey: ['system', 'roles', filters, paging],
    queryFn: () => roleApi.page({ ...filters, ...paging }),
    placeholderData: keepPreviousData,
  });

  const refresh = () => {
    queryClient.invalidateQueries({ queryKey: ['system', 'roles'] });
    queryClient.invalidateQueries({ queryKey: ME_QUERY_KEY });
  };

  const remove = useMutation({
    mutationFn: roleApi.remove,
    onSuccess: () => {
      message.success('已删除');
      refresh();
    },
    onError: (error) => message.error(error.message),
  });

  const columns: TableColumnsType<RoleView> = [
    { title: '角色名称', dataIndex: 'name' },
    { title: '编码', dataIndex: 'code', render: (v) => <code>{v}</code> },
    {
      title: '数据范围',
      dataIndex: 'dataScope',
      render: (v: DataScope) => <Tag>{DATA_SCOPE_OPTIONS.find((o) => o.value === v)?.label}</Tag>,
    },
    { title: '排序', dataIndex: 'sort', width: 80 },
    { title: '状态', dataIndex: 'status', width: 90, render: (v) => <StatusTag status={v} /> },
    { title: '备注', dataIndex: 'remark', ellipsis: true, render: (v) => v || '-' },
    { title: '创建时间', dataIndex: 'createdAt', width: 180, render: formatDateTime },
    {
      title: '操作',
      width: 140,
      render: (_, record) =>
        record.code === BUILTIN_ADMIN_CODE ? (
          <Tag>内置</Tag>
        ) : (
          <Space size={0}>
            <Auth code={PERMS.role.update}>
              <Button type="link" size="small" onClick={() => setEditingId(record.id)}>
                编辑
              </Button>
            </Auth>
            <Auth code={PERMS.role.delete}>
              <Button
                type="link"
                size="small"
                danger
                onClick={() =>
                  modal.confirm({
                    title: `删除角色「${record.name}」？`,
                    content: '已分配给用户的角色不能删除。',
                    okButtonProps: { danger: true },
                    onOk: () => remove.mutateAsync(record.id),
                  })
                }
              >
                删除
              </Button>
            </Auth>
          </Space>
        ),
    },
  ];

  return (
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
          <Input allowClear placeholder="名称或编码" />
        </Form.Item>
        <Form.Item name="status" label="状态">
          <Select allowClear options={STATUS_OPTIONS} style={{ width: 120 }} placeholder="全部" />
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
                setPaging((p) => ({ ...p, pageNum: 1 }));
              }}
            >
              重置
            </Button>
          </Space>
        </Form.Item>
        <Form.Item style={{ marginLeft: 'auto', marginInlineEnd: 0 }}>
          {can(PERMS.role.create) && (
            <Button type="primary" icon={<PlusOutlined />} onClick={() => setEditingId('new')}>
              新增角色
            </Button>
          )}
        </Form.Item>
      </Form>

      <Table
        rowKey="id"
        loading={isFetching}
        columns={columns}
        dataSource={data?.records}
        pagination={{
          current: paging.pageNum,
          pageSize: paging.pageSize,
          total: data?.total,
          showSizeChanger: true,
          showTotal: (total) => `共 ${total} 条`,
          onChange: (pageNum, pageSize) => setPaging({ pageNum, pageSize }),
        }}
      />

      {editingId && (
        <RoleFormModal
          roleId={editingId === 'new' ? undefined : editingId}
          onClose={() => setEditingId(null)}
          onSaved={() => {
            setEditingId(null);
            refresh();
          }}
        />
      )}
    </Card>
  );
}

function RoleFormModal({
  roleId,
  onClose,
  onSaved,
}: {
  roleId?: string;
  onClose: () => void;
  onSaved: () => void;
}) {
  const detail = useQuery({
    queryKey: ['system', 'roles', 'detail', roleId],
    queryFn: () => roleApi.detail(roleId!),
    enabled: !!roleId,
    gcTime: 0,
  });
  const menus = useQuery({ queryKey: ['system', 'menus'], queryFn: menuApi.tree });
  const depts = useQuery({ queryKey: ['system', 'depts', {}], queryFn: () => deptApi.tree() });

  const loading = (roleId && !detail.data) || !menus.data || !depts.data;
  return (
    <Modal
      open
      width={720}
      title={roleId ? '编辑角色' : '新增角色'}
      onCancel={onClose}
      footer={null}
    >
      {loading ? (
        <Spin style={{ display: 'block', padding: 48 }} />
      ) : (
        <RoleForm
          role={detail.data}
          menus={menus.data!}
          depts={depts.data!}
          onClose={onClose}
          onSaved={onSaved}
        />
      )}
    </Modal>
  );
}

function RoleForm({
  role,
  menus,
  depts,
  onClose,
  onSaved,
}: {
  role?: RoleDetail;
  menus: MenuView[];
  depts: DeptNode[];
  onClose: () => void;
  onSaved: () => void;
}) {
  const { message } = App.useApp();
  const [form] = Form.useForm<RoleSaveRequest>();
  const dataScope = Form.useWatch('dataScope', form);
  const [checkedMenuIds, setCheckedMenuIds] = useState<string[]>(role?.menuIds ?? []);
  const menuIndex = useMemo(() => indexTree(menus), [menus]);
  const allMenuIds = useMemo(() => collectIds(menus), [menus]);
  const menuTreeData = useMemo(() => toMenuTreeData(menus), [menus]);

  const save = useMutation({
    mutationFn: async (values: RoleSaveRequest) => {
      const body = {
        ...values,
        menuIds: checkedMenuIds,
        deptIds: values.dataScope === 2 ? (values.deptIds ?? []) : [],
      };
      if (role) {
        await roleApi.update(role.id, body);
      } else {
        await roleApi.create(body);
      }
    },
    onSuccess: () => {
      message.success('已保存，相关用户的权限立即生效');
      onSaved();
    },
    onError: (error) => message.error(error.message),
  });

  /** 勾选时带上全部下级和上级（否则侧边栏看不到入口）；取消时带走全部下级 */
  const onCheck = (key: string, checked: boolean) => {
    const current = new Set(checkedMenuIds);
    if (checked) {
      [key, ...menuIndex.descendants(key), ...menuIndex.ancestors(key)].forEach((id) =>
        current.add(id),
      );
    } else {
      [key, ...menuIndex.descendants(key)].forEach((id) => current.delete(id));
    }
    setCheckedMenuIds([...current]);
  };

  return (
    <Form
      form={form}
      layout="vertical"
      initialValues={role ?? { dataScope: 5, sort: 0, status: 1, menuIds: [], deptIds: [] }}
      onFinish={(values) => save.mutate(values)}
    >
      <Space size={16} style={{ display: 'flex' }} align="start">
        <Form.Item
          name="name"
          label="角色名称"
          rules={[{ required: true, message: '请输入角色名称' }]}
          style={{ width: 200 }}
        >
          <Input maxLength={64} />
        </Form.Item>
        <Form.Item
          name="code"
          label="角色编码"
          rules={[
            { required: true, message: '请输入角色编码' },
            { pattern: /^[a-z][a-z0-9_-]*$/, message: '小写字母开头，可含数字、下划线、短横线' },
          ]}
          style={{ width: 200 }}
        >
          <Input maxLength={64} />
        </Form.Item>
        <Form.Item name="sort" label="排序" rules={[{ required: true }]}>
          <InputNumber min={0} />
        </Form.Item>
        <Form.Item name="status" label="状态">
          <Radio.Group options={STATUS_OPTIONS} />
        </Form.Item>
      </Space>

      <Space size={16} style={{ display: 'flex' }} align="start">
        <Form.Item
          name="dataScope"
          label="数据范围"
          rules={[{ required: true }]}
          style={{ width: 200 }}
        >
          <Select options={DATA_SCOPE_OPTIONS} />
        </Form.Item>
        {dataScope === 2 && (
          <Form.Item name="deptIds" label="可见部门" style={{ width: 440 }}>
            <TreeSelect
              treeCheckable
              treeDefaultExpandAll
              showCheckedStrategy={TreeSelect.SHOW_ALL}
              fieldNames={{ label: 'name', value: 'id', children: 'children' }}
              treeData={depts}
              placeholder="选择部门"
            />
          </Form.Item>
        )}
      </Space>

      <Form.Item
        label={
          <Space>
            菜单与按钮权限
            <Button size="small" type="link" onClick={() => setCheckedMenuIds(allMenuIds)}>
              全选
            </Button>
            <Button size="small" type="link" onClick={() => setCheckedMenuIds([])}>
              清空
            </Button>
          </Space>
        }
      >
        <div
          style={{
            maxHeight: 280,
            overflow: 'auto',
            border: '1px solid var(--ant-color-border-secondary)',
            borderRadius: 6,
            padding: 8,
          }}
        >
          <Tree
            checkable
            checkStrictly
            defaultExpandAll
            selectable={false}
            treeData={menuTreeData}
            checkedKeys={checkedMenuIds}
            onCheck={(_, info) => onCheck(String(info.node.key), info.checked)}
          />
        </div>
      </Form.Item>

      <Form.Item name="remark" label="备注">
        <Input.TextArea maxLength={255} rows={2} />
      </Form.Item>

      <div style={{ textAlign: 'right' }}>
        <Space>
          <Button onClick={onClose}>取消</Button>
          <Button type="primary" htmlType="submit" loading={save.isPending}>
            保存
          </Button>
        </Space>
      </div>
    </Form>
  );
}
