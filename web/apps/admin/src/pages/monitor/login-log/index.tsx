import { loginLogApi, type LoginLogQuery, type LoginLogView, type LoginType } from '@app/shared';
import { keepPreviousData, useQuery } from '@tanstack/react-query';
import {
  Button,
  Card,
  DatePicker,
  Form,
  Input,
  Select,
  Space,
  Table,
  Tag,
  Tooltip,
  type TableColumnsType,
} from 'antd';
import { useState } from 'react';
import { formatDateTime } from '../../../lib/format';
import { describeUserAgent } from '../../../lib/userAgent';

interface Formattable {
  format(template: string): string;
}

type SearchValues = {
  username?: string;
  ip?: string;
  status?: 0 | 1;
  loginType?: LoginType;
  range?: [Formattable | null, Formattable | null] | null;
};

type Filters = Omit<LoginLogQuery, 'pageNum' | 'pageSize'>;

const LOGIN_TYPE_LABEL: Record<LoginType, string> = { PASSWORD: '账号密码', EMAIL: '邮箱验证码' };

const STATUS_OPTIONS = [
  { label: '成功', value: 1 },
  { label: '失败', value: 0 },
];

function toFilters({ range, ...rest }: SearchValues): Filters {
  return {
    ...rest,
    beginDate: range?.[0]?.format('YYYY-MM-DD'),
    endDate: range?.[1]?.format('YYYY-MM-DD'),
  };
}

export default function LoginLogPage() {
  const [searchForm] = Form.useForm<SearchValues>();
  const [filters, setFilters] = useState<Filters>({});
  const [paging, setPaging] = useState({ pageNum: 1, pageSize: 10 });

  const { data, isFetching } = useQuery({
    queryKey: ['monitor', 'login-logs', filters, paging],
    queryFn: () => loginLogApi.page({ ...filters, ...paging }),
    placeholderData: keepPreviousData,
  });

  const columns: TableColumnsType<LoginLogView> = [
    { title: '账号', dataIndex: 'username' },
    {
      title: '方式',
      dataIndex: 'loginType',
      width: 110,
      render: (v: LoginType) => LOGIN_TYPE_LABEL[v],
    },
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
    {
      title: '结果',
      dataIndex: 'status',
      width: 90,
      render: (v: 0 | 1) =>
        v === 1 ? <Tag color="success">成功</Tag> : <Tag color="error">失败</Tag>,
    },
    { title: '失败原因', dataIndex: 'msg', ellipsis: true, render: (v) => v || '-' },
    { title: '时间', dataIndex: 'createdAt', width: 170, render: formatDateTime },
  ];

  return (
    <Card>
      <Form
        form={searchForm}
        layout="inline"
        onFinish={(values) => {
          setFilters(toFilters(values));
          setPaging((p) => ({ ...p, pageNum: 1 }));
        }}
        style={{ marginBottom: 16, rowGap: 8 }}
      >
        <Form.Item name="username" label="账号">
          <Input allowClear placeholder="用户名或邮箱" />
        </Form.Item>
        <Form.Item name="ip" label="IP">
          <Input allowClear placeholder="前缀匹配" style={{ width: 140 }} />
        </Form.Item>
        <Form.Item name="loginType" label="方式">
          <Select
            allowClear
            placeholder="全部"
            style={{ width: 130 }}
            options={Object.entries(LOGIN_TYPE_LABEL).map(([value, label]) => ({ value, label }))}
          />
        </Form.Item>
        <Form.Item name="status" label="结果">
          <Select allowClear placeholder="全部" style={{ width: 100 }} options={STATUS_OPTIONS} />
        </Form.Item>
        <Form.Item name="range" label="日期">
          <DatePicker.RangePicker />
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
      </Form>

      <Table
        rowKey="id"
        loading={isFetching}
        columns={columns}
        dataSource={data?.records}
        scroll={{ x: 1200 }}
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
  );
}
