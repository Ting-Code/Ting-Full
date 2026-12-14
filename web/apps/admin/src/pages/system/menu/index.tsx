import { PlusOutlined } from '@ant-design/icons';
import { menuApi, PERMS, type MenuSaveRequest, type MenuView } from '@app/shared';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import {
  Alert,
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
  Table,
  Tag,
  TreeSelect,
  type TableColumnsType,
} from 'antd';
import { useState } from 'react';
import Auth from '../../../auth/Auth';
import { ME_QUERY_KEY, usePermission } from '../../../auth/useMe';
import StatusTag, { STATUS_OPTIONS } from '../../../components/StatusTag';
import { MENU_ICON_NAMES, menuIcon } from '../../../layouts/icons';
import { toTableTree } from '../../../lib/tree';

const TYPE_META = {
  D: { label: '目录', color: 'blue' },
  M: { label: '页面', color: 'green' },
  B: { label: '按钮', color: 'orange' },
} as const;

type Editing = { record?: MenuView; parent?: MenuView };

/** 上级只能是目录或页面；页面下只挂按钮 */
function parentOptions(nodes: MenuView[]): MenuView[] {
  return nodes
    .filter((node) => node.type !== 'B')
    .map((node) => ({ ...node, children: parentOptions(node.children) }));
}

export default function MenuPage() {
  const can = usePermission();
  const queryClient = useQueryClient();
  const { message, modal } = App.useApp();
  const [editing, setEditing] = useState<Editing | null>(null);

  const { data = [], isFetching } = useQuery({
    queryKey: ['system', 'menus'],
    queryFn: menuApi.tree,
  });

  const refresh = () => {
    queryClient.invalidateQueries({ queryKey: ['system', 'menus'] });
    // 侧边栏和权限码也来自菜单
    queryClient.invalidateQueries({ queryKey: ME_QUERY_KEY });
  };

  const remove = useMutation({
    mutationFn: menuApi.remove,
    onSuccess: () => {
      message.success('已删除');
      refresh();
    },
    onError: (error) => message.error(error.message),
  });

  const columns: TableColumnsType<MenuView> = [
    {
      title: '名称',
      dataIndex: 'name',
      render: (name, record) => (
        <Space>
          {record.type !== 'B' && menuIcon(record.icon)}
          {name}
        </Space>
      ),
    },
    {
      title: '类型',
      dataIndex: 'type',
      width: 80,
      render: (type: MenuView['type']) => (
        <Tag color={TYPE_META[type].color}>{TYPE_META[type].label}</Tag>
      ),
    },
    { title: '权限码', dataIndex: 'permCode', render: (v) => (v ? <code>{v}</code> : '-') },
    { title: '路由', dataIndex: 'path', render: (v) => v || '-' },
    { title: '组件', dataIndex: 'component', render: (v) => v || '-' },
    { title: '排序', dataIndex: 'sort', width: 70 },
    {
      title: '显示',
      dataIndex: 'visible',
      width: 70,
      render: (v, record) => (record.type === 'B' ? '-' : v ? '是' : '否'),
    },
    { title: '状态', dataIndex: 'status', width: 80, render: (v) => <StatusTag status={v} /> },
    {
      title: '操作',
      width: 200,
      render: (_, record) => (
        <Space size={0}>
          {record.type !== 'B' && (
            <Auth code={PERMS.menu.create}>
              <Button type="link" size="small" onClick={() => setEditing({ parent: record })}>
                {record.type === 'M' ? '加按钮' : '新增下级'}
              </Button>
            </Auth>
          )}
          <Auth code={PERMS.menu.update}>
            <Button type="link" size="small" onClick={() => setEditing({ record })}>
              编辑
            </Button>
          </Auth>
          <Auth code={PERMS.menu.delete}>
            <Button
              type="link"
              size="small"
              danger
              onClick={() =>
                modal.confirm({
                  title: `删除「${record.name}」？`,
                  content: '有下级时不能删除；已分配给角色的授权会一并移除。',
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
    <Card
      title="菜单与按钮权限"
      extra={
        can(PERMS.menu.create) && (
          <Button type="primary" icon={<PlusOutlined />} onClick={() => setEditing({})}>
            新增顶级目录
          </Button>
        )
      }
    >
      <Table
        key={data.length ? 'loaded' : 'empty'}
        rowKey="id"
        size="middle"
        loading={isFetching}
        columns={columns}
        dataSource={toTableTree(data)}
        pagination={false}
        expandable={{ defaultExpandAllRows: true }}
      />
      {editing && (
        <MenuFormModal
          editing={editing}
          tree={data}
          onClose={() => setEditing(null)}
          onSaved={() => {
            setEditing(null);
            refresh();
          }}
        />
      )}
    </Card>
  );
}

function MenuFormModal({
  editing,
  tree,
  onClose,
  onSaved,
}: {
  editing: Editing;
  tree: MenuView[];
  onClose: () => void;
  onSaved: () => void;
}) {
  const { message } = App.useApp();
  const [form] = Form.useForm<MenuSaveRequest>();
  const type = Form.useWatch('type', form);
  const { record, parent } = editing;

  const save = useMutation({
    mutationFn: async (values: MenuSaveRequest) => {
      if (record) {
        await menuApi.update(record.id, values);
      } else {
        await menuApi.create(values);
      }
    },
    onSuccess: () => {
      message.success('已保存');
      onSaved();
    },
    onError: (error) => message.error(error.message),
  });

  const initialValues: Partial<MenuSaveRequest> = record
    ? {
        parentId: record.parentId,
        type: record.type,
        name: record.name,
        path: record.path ?? undefined,
        component: record.component ?? undefined,
        icon: record.icon ?? undefined,
        permCode: record.permCode ?? undefined,
        sort: record.sort,
        visible: record.visible,
        status: record.status,
      }
    : {
        parentId: parent?.id ?? '0',
        type: parent?.type === 'M' ? 'B' : parent ? 'M' : 'D',
        sort: 0,
        visible: 1,
        status: 1,
      };

  return (
    <Modal
      open
      width={620}
      title={record ? '编辑菜单' : '新增菜单'}
      onCancel={onClose}
      onOk={() => form.submit()}
      confirmLoading={save.isPending}
      destroyOnHidden
    >
      <Form
        form={form}
        layout="vertical"
        initialValues={initialValues}
        onFinish={(values) => save.mutate(values)}
      >
        <Form.Item name="parentId" label="上级" rules={[{ required: true }]}>
          <TreeSelect
            treeDefaultExpandAll
            fieldNames={{ label: 'name', value: 'id', children: 'children' }}
            treeData={[{ id: '0', name: '顶级', children: parentOptions(tree) } as MenuView]}
          />
        </Form.Item>
        <Form.Item name="type" label="类型" rules={[{ required: true }]}>
          <Radio.Group
            optionType="button"
            options={[
              { label: '目录', value: 'D' },
              { label: '页面', value: 'M' },
              { label: '按钮', value: 'B' },
            ]}
          />
        </Form.Item>
        <Form.Item name="name" label="名称" rules={[{ required: true, message: '请输入名称' }]}>
          <Input maxLength={64} />
        </Form.Item>

        {type !== 'B' && (
          <Space size={16} style={{ display: 'flex' }} align="start">
            <Form.Item
              name="path"
              label="路由"
              rules={[{ required: true, message: '请输入路由' }]}
              style={{ width: 260 }}
            >
              <Input placeholder="/system/user" />
            </Form.Item>
            <Form.Item name="icon" label="图标" style={{ width: 260 }}>
              <Select
                allowClear
                showSearch
                options={MENU_ICON_NAMES.map((name) => ({
                  value: name,
                  label: (
                    <Space>
                      {menuIcon(name)}
                      {name}
                    </Space>
                  ),
                }))}
              />
            </Form.Item>
          </Space>
        )}

        {type === 'M' && (
          <Form.Item
            name="component"
            label="组件"
            tooltip="对应前端 src/pages/<组件>/index.tsx"
            rules={[{ required: true, message: '请输入组件' }]}
          >
            <Input placeholder="system/user" />
          </Form.Item>
        )}

        {type !== 'D' && (
          <Form.Item
            name="permCode"
            label="权限码"
            tooltip="后端 @PreAuthorize 和前端按钮都按它判断"
            rules={[{ required: type === 'B', message: '按钮必须填写权限码' }]}
          >
            <Input placeholder="system:user:create" />
          </Form.Item>
        )}

        <Space size={16} style={{ display: 'flex' }}>
          <Form.Item name="sort" label="排序" rules={[{ required: true }]}>
            <InputNumber min={0} />
          </Form.Item>
          {type !== 'B' && (
            <Form.Item name="visible" label="在侧边栏显示">
              <Radio.Group
                options={[
                  { label: '显示', value: 1 },
                  { label: '隐藏', value: 0 },
                ]}
              />
            </Form.Item>
          )}
          <Form.Item name="status" label="状态">
            <Radio.Group options={STATUS_OPTIONS} />
          </Form.Item>
        </Space>

        {type === 'M' && (
          <Alert type="info" showIcon title="新页面还需要在前端 src/pages 下建对应的组件文件。" />
        )}
      </Form>
    </Modal>
  );
}
