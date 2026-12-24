import { ReloadOutlined } from '@ant-design/icons';
import { onlineApi, PERMS, type OnlineQuery, type OnlineSession } from '@app/shared';
import { keepPreviousData, useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import {
  App,
  Button,
  Card,
  Form,
  Input,
  Space,
  Table,
  Tag,
  Tooltip,
  type TableColumnsType,
} from 'antd';
import { useState } from 'react';
import Auth from '../../../auth/Auth';
import { formatDateTime } from '../../../lib/format';
import { describeUserAgent } from '../../../lib/userAgent';

type Filters = Omit<OnlineQuery, 'pageNum' | 'pageSize'>;

const QUERY_KEY = ['monitor', 'online'];

export default function OnlinePage() {
  const queryClient = useQueryClient();
  const { message, modal } = App.useApp();
  const [searchForm] = Form.useForm<Filters>();
  const [filters, setFilters] = useState<Filters>({});
  const [paging, setPaging] = useState({ pageNum: 1, pageSize: 10 });

  const { data, isFetching, refetch } = useQuery({
    queryKey: [...QUERY_KEY, filters, paging],
    queryFn: () => onlineApi.page({ ...filters, ...paging }),
    placeholderData: keepPreviousData,
  });

  const kick = useMutation({
    mutationFn: onlineApi.kick,
    onSuccess: () => {
      message.success('已强制下线');
      queryClient.invalidateQueries({ queryKey: QUERY_KEY });
    },
    onError: (error) => message.error(error.message),
  });

  const columns: TableColumnsType<OnlineSession> = [
    {
      title: '用户',
      dataIndex: 'username',
      width: 260,
      render: (_, s) => (
        <Space size={4} style={{ whiteSpace: 'nowrap' }}>
          <span>{s.username}</span>
          {s.nickname && <span style={{ color: 'var(--ant-color-text-tertiary)' }}>（{s.nickname}）</span>}
          {s.current && <Tag color="processing">当前会话</Tag>}
        </Space>
      ),
    },
    { title: '部门', dataIndex: 'deptName', width: 120, render: (v) => v || '-' },
    { title: '客户端', dataIndex: 'client', width: 90, render: (v) => <Tag>{v}</Tag> },
    { title: 'IP', dataIndex: 'ip', width: 140 },
    {
      title: '浏览器',
      dataIndex: 'userAgent',
      width: 190,
      ellipsis: { showTitle: false },
      render: (v: string) => (
        <Tooltip title={v} placement="topLeft">
          {describeUserAgent(v)}
        </Tooltip>
      ),
    },
    { title: '登录时间', dataIndex: 'loginAt', width: 170, render: formatDateTime },
    { title: '最后访问', dataIndex: 'lastAccessAt', width: 170, render: formatDateTime },
    { title: '最长有效至', dataIndex: 'expireAt', width: 170, render: formatDateTime },
    {
      title: '操作',
      width: 100,
      fixed: 'right',
      render: (_, s) =>
        s.current ? (
          <span style={{ color: 'var(--ant-color-text-quaternary)' }}>-</span>
        ) : (
          <Auth code={PERMS.online.kick}>
            <Button
              type="link"
              size="small"
              danger
              onClick={() =>
                modal.confirm({
                  title: `强制下线「${s.username}」？`,
                  content: '对方这次登录会立即失效，需要重新登录。',
                  okButtonProps: { danger: true },
                  onOk: () => kick.mutateAsync(s.id),
                })
              }
            >
              强制下线
            </Button>
          </Auth>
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
        <Form.Item name="username" label="用户名">
          <Input allowClear placeholder="模糊匹配" />
        </Form.Item>
        <Form.Item name="ip" label="IP">
          <Input allowClear placeholder="前缀匹配" />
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
          <Button icon={<ReloadOutlined />} onClick={() => refetch()}>
            刷新
          </Button>
        </Form.Item>
      </Form>

      <Table
        rowKey="id"
        loading={isFetching}
        columns={columns}
        dataSource={data?.records}
        scroll={{ x: 1280 }}
        pagination={{
          current: paging.pageNum,
          pageSize: paging.pageSize,
          total: data?.total,
          showSizeChanger: true,
          showTotal: (total) => `共 ${total} 个会话`,
          onChange: (pageNum, pageSize) => setPaging({ pageNum, pageSize }),
        }}
      />
    </Card>
  );
}