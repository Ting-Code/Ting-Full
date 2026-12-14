import { PlusOutlined } from '@ant-design/icons';
import { deptApi, PERMS, type DeptNode, type DeptSaveRequest, type Status } from '@app/shared';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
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
  Table,
  TreeSelect,
  type TableColumnsType,
} from 'antd';
import { useState } from 'react';
import Auth from '../../../auth/Auth';
import { usePermission } from '../../../auth/useMe';
import StatusTag, { STATUS_OPTIONS } from '../../../components/StatusTag';
import { formatDateTime } from '../../../lib/format';
import { toTableTree } from '../../../lib/tree';

type Editing = { record?: DeptNode; parentId?: string };

export default function DeptPage() {
  const can = usePermission();
  const queryClient = useQueryClient();
  const { message, modal } = App.useApp();
  const [searchForm] = Form.useForm<{ name?: string; status?: Status }>();
  const [filters, setFilters] = useState<{ name?: string; status?: Status }>({});
  const [editing, setEditing] = useState<Editing | null>(null);

  const { data = [], isFetching } = useQuery({
    queryKey: ['system', 'depts', filters],
    queryFn: () => deptApi.tree(filters),
  });

  const remove = useMutation({
    mutationFn: deptApi.remove,
    onSuccess: () => {
      message.success('已删除');
      queryClient.invalidateQueries({ queryKey: ['system', 'depts'] });
    },
    onError: (error) => message.error(error.message),
  });

  const columns: TableColumnsType<DeptNode> = [
    { title: '部门名称', dataIndex: 'name' },
    { title: '负责人', dataIndex: 'leader', render: (v) => v || '-' },
    { title: '电话', dataIndex: 'phone', render: (v) => v || '-' },
    { title: '排序', dataIndex: 'sort', width: 80 },
    { title: '状态', dataIndex: 'status', width: 90, render: (v) => <StatusTag status={v} /> },
    { title: '创建时间', dataIndex: 'createdAt', width: 180, render: formatDateTime },
    {
      title: '操作',
      width: 200,
      render: (_, record) => (
        <Space size={0}>
          <Auth code={PERMS.dept.create}>
            <Button type="link" size="small" onClick={() => setEditing({ parentId: record.id })}>
              新增下级
            </Button>
          </Auth>
          <Auth code={PERMS.dept.update}>
            <Button type="link" size="small" onClick={() => setEditing({ record })}>
              编辑
            </Button>
          </Auth>
          <Auth code={PERMS.dept.delete}>
            <Button
              type="link"
              size="small"
              danger
              onClick={() =>
                modal.confirm({
                  title: `删除部门「${record.name}」？`,
                  content: '有下级部门或用户时不能删除。',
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
        onFinish={(values) => setFilters(values)}
        style={{ marginBottom: 16, rowGap: 8 }}
      >
        <Form.Item name="name" label="部门名称">
          <Input allowClear placeholder="模糊匹配" />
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
              }}
            >
              重置
            </Button>
          </Space>
        </Form.Item>
        <Form.Item style={{ marginLeft: 'auto', marginInlineEnd: 0 }}>
          {can(PERMS.dept.create) && (
            <Button
              type="primary"
              icon={<PlusOutlined />}
              onClick={() => setEditing({ parentId: '0' })}
            >
              新增部门
            </Button>
          )}
        </Form.Item>
      </Form>

      <Table
        key={data.length ? 'loaded' : 'empty'}
        rowKey="id"
        loading={isFetching}
        columns={columns}
        dataSource={toTableTree(data)}
        pagination={false}
        expandable={{ defaultExpandAllRows: true }}
      />

      {editing && (
        <DeptFormModal
          editing={editing}
          tree={data}
          onClose={() => setEditing(null)}
          onSaved={() => {
            setEditing(null);
            queryClient.invalidateQueries({ queryKey: ['system', 'depts'] });
          }}
        />
      )}
    </Card>
  );
}

function DeptFormModal({
  editing,
  tree,
  onClose,
  onSaved,
}: {
  editing: Editing;
  tree: DeptNode[];
  onClose: () => void;
  onSaved: () => void;
}) {
  const { message } = App.useApp();
  const [form] = Form.useForm<DeptSaveRequest>();
  const record = editing.record;

  const save = useMutation({
    mutationFn: async (values: DeptSaveRequest) => {
      if (record) {
        await deptApi.update(record.id, values);
      } else {
        await deptApi.create(values);
      }
    },
    onSuccess: () => {
      message.success('已保存');
      onSaved();
    },
    onError: (error) => message.error(error.message),
  });

  const initialValues: Partial<DeptSaveRequest> = record
    ? {
        parentId: record.parentId,
        name: record.name,
        sort: record.sort,
        leader: record.leader ?? undefined,
        phone: record.phone ?? undefined,
        status: record.status,
      }
    : { parentId: editing.parentId ?? '0', sort: 0, status: 1 };

  return (
    <Modal
      open
      title={record ? '编辑部门' : '新增部门'}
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
        <Form.Item name="parentId" label="上级部门" rules={[{ required: true }]}>
          <TreeSelect
            treeDefaultExpandAll
            fieldNames={{ label: 'name', value: 'id', children: 'children' }}
            treeData={[{ id: '0', name: '顶级', children: tree } as DeptNode]}
          />
        </Form.Item>
        <Form.Item
          name="name"
          label="部门名称"
          rules={[{ required: true, message: '请输入部门名称' }]}
        >
          <Input maxLength={64} />
        </Form.Item>
        <Space size={16} style={{ display: 'flex' }}>
          <Form.Item name="leader" label="负责人">
            <Input maxLength={64} />
          </Form.Item>
          <Form.Item name="phone" label="电话">
            <Input maxLength={32} />
          </Form.Item>
        </Space>
        <Space size={16} style={{ display: 'flex' }}>
          <Form.Item name="sort" label="排序" rules={[{ required: true }]}>
            <InputNumber min={0} />
          </Form.Item>
          <Form.Item name="status" label="状态" rules={[{ required: true }]}>
            <Radio.Group options={STATUS_OPTIONS} />
          </Form.Item>
        </Space>
      </Form>
    </Modal>
  );
}
