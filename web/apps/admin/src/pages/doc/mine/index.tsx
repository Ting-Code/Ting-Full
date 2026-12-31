import { PlusOutlined } from '@ant-design/icons';
import { docApi, PERMS, publicPageUrl, type DocSummary } from '@app/shared';
import { keepPreviousData, useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { App, Button, Card, Form, Input, Modal, Space, Table, Typography, type TableColumnsType } from 'antd';
import { useState } from 'react';
import { useNavigate } from 'react-router';
import './mine.css';
import Auth from '../../../auth/Auth';
import { usePermission } from '../../../auth/useMe';
import { formatDateTime } from '../../../lib/format';

export default function DocMinePage() {
  const navigate = useNavigate();
  const queryClient = useQueryClient();
  const { message, modal } = App.useApp();
  const can = usePermission();
  const [paging, setPaging] = useState({ pageNum: 1, pageSize: 10 });
  const [creating, setCreating] = useState(false);
  const [form] = Form.useForm<{ title: string }>();

  const { data, isFetching } = useQuery({
    queryKey: ['doc', 'mine', paging],
    queryFn: () => docApi.page(paging),
    placeholderData: keepPreviousData,
  });

  const create = useMutation({
    mutationFn: docApi.create,
    onSuccess: (doc) => {
      message.success('已创建');
      setCreating(false);
      form.resetFields();
      queryClient.invalidateQueries({ queryKey: ['doc', 'mine'] });
      navigate(`/doc/edit?id=${doc.id}`);
    },
    onError: (error) => message.error(error.message),
  });

  const remove = useMutation({
    mutationFn: docApi.remove,
    onSuccess: () => {
      message.success('已删除');
      queryClient.invalidateQueries({ queryKey: ['doc', 'mine'] });
    },
    onError: (error) => message.error(error.message),
  });

  const columns: TableColumnsType<DocSummary> = [
    {
      title: '标题',
      dataIndex: 'title',
      width: 320,
      render: (title, row) => (
        <Button
          type="link"
          className="doc-mine-title"
          style={{ padding: 0 }}
          onClick={() => navigate(`/doc/edit?id=${row.id}`)}
        >
          {title}
        </Button>
      ),
    },
    {
      title: '公开链接',
      dataIndex: 'publicPath',
      width: 280,
      ellipsis: true,
      render: (path: string) => (
        <Typography.Link href={publicPageUrl(path)} target="_blank" rel="noreferrer">
          {path}
        </Typography.Link>
      ),
    },
    { title: '版本', dataIndex: 'version', width: 80 },
    {
      title: '更新时间',
      dataIndex: 'updatedAt',
      width: 180,
      render: (v: string) => formatDateTime(v),
    },
    {
      title: '操作',
      width: 160,
      render: (_, row) => (
        <Space size="middle">
          <Button type="link" style={{ padding: 0 }} onClick={() => navigate(`/doc/edit?id=${row.id}`)}>
            编辑
          </Button>
          {can(PERMS.doc.delete) && (
            <Button
              type="link"
              danger
              style={{ padding: 0 }}
              loading={remove.isPending}
              onClick={() =>
                modal.confirm({
                  title: `删除「${row.title}」？`,
                  content: '删除后公开链接将不可访问。',
                  okText: '删除',
                  okType: 'danger',
                  onOk: () => remove.mutateAsync(row.id),
                })
              }
            >
              删除
            </Button>
          )}
        </Space>
      ),
    },
  ];

  return (
    <Card
      title="我的页面"
      extra={
        <Auth code={PERMS.doc.create}>
          <Button type="primary" icon={<PlusOutlined />} onClick={() => setCreating(true)}>
            新建 HTML 页
          </Button>
        </Auth>
      }
    >
      <Table
        rowKey="id"
        className="doc-mine-table"
        tableLayout="fixed"
        scroll={{ x: 1040 }}
        loading={isFetching}
        columns={columns}
        dataSource={data?.records ?? []}
        pagination={{
          current: paging.pageNum,
          pageSize: paging.pageSize,
          total: data?.total ?? 0,
          showSizeChanger: true,
          onChange: (pageNum, pageSize) => setPaging({ pageNum, pageSize }),
        }}
      />

      <Modal
        title="新建 HTML 页"
        open={creating}
        onCancel={() => {
          setCreating(false);
          form.resetFields();
        }}
        onOk={() => form.submit()}
        confirmLoading={create.isPending}
        destroyOnHidden
      >
        <Form form={form} layout="vertical" onFinish={(values) => create.mutate(values)}>
          <Form.Item name="title" label="标题" rules={[{ required: true, message: '请填写标题' }]}>
            <Input maxLength={200} placeholder="页面标题" autoFocus />
          </Form.Item>
        </Form>
      </Modal>
    </Card>
  );
}