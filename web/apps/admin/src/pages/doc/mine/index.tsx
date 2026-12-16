import { PlusOutlined } from '@ant-design/icons';
import { docApi, PERMS, publicPageUrl, type DocSummary } from '@app/shared';
import { keepPreviousData, useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { App, Button, Card, Form, Input, Modal, Table, Typography, type TableColumnsType } from 'antd';
import { useState } from 'react';
import { useNavigate } from 'react-router';
import Auth from '../../../auth/Auth';
import { formatDateTime } from '../../../lib/format';

export default function DocMinePage() {
  const navigate = useNavigate();
  const queryClient = useQueryClient();
  const { message } = App.useApp();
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

  const columns: TableColumnsType<DocSummary> = [
    {
      title: '标题',
      dataIndex: 'title',
      render: (title, row) => (
        <Button type="link" style={{ padding: 0 }} onClick={() => navigate(`/doc/edit?id=${row.id}`)}>
          {title}
        </Button>
      ),
    },
    {
      title: '公开链接',
      dataIndex: 'publicPath',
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
      width: 100,
      render: (_, row) => (
        <Button type="link" onClick={() => navigate(`/doc/edit?id=${row.id}`)}>
          编辑
        </Button>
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
