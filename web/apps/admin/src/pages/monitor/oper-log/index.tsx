import { OPER_LOG_MODULES, operLogApi, type OperLogQuery, type OperLogView } from '@app/shared';
import { keepPreviousData, useQuery } from '@tanstack/react-query';
import {
  Button,
  Card,
  DatePicker,
  Descriptions,
  Drawer,
  Form,
  Input,
  Select,
  Space,
  Table,
  Tag,
  Typography,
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
  module?: string;
  action?: string;
  status?: 0 | 1;
  range?: [Formattable | null, Formattable | null] | null;
};

type Filters = Omit<OperLogQuery, 'pageNum' | 'pageSize'>;

const STATUS_OPTIONS = [
  { label: '成功', value: 1 },
  { label: '失败', value: 0 },
];

const METHOD_COLOR: Record<string, string> = { POST: 'green', PUT: 'blue', DELETE: 'red' };

function toFilters({ range, ...rest }: SearchValues): Filters {
  return {
    ...rest,
    beginDate: range?.[0]?.format('YYYY-MM-DD'),
    endDate: range?.[1]?.format('YYYY-MM-DD'),
  };
}

/** 参数过长时后端会截断，截断后不是合法 JSON，原样显示 */
function prettyJson(raw: string | null): string {
  if (!raw) {
    return '-';
  }
  try {
    return JSON.stringify(JSON.parse(raw), null, 2);
  } catch {
    return raw;
  }
}

function StatusTag({ status }: { status: 0 | 1 }) {
  return status === 1 ? <Tag color="success">成功</Tag> : <Tag color="error">失败</Tag>;
}

function OperLogDetail({ id, onClose }: { id: string | null; onClose: () => void }) {
  const { data, isFetching } = useQuery({
    queryKey: ['monitor', 'oper-logs', 'detail', id],
    queryFn: () => operLogApi.detail(id!),
    enabled: id !== null,
  });

  return (
    <Drawer title="操作详情" size={640} open={id !== null} onClose={onClose} loading={isFetching}>
      {data && (
        <Descriptions column={1} bordered size="small" styles={{ label: { width: 100 } }}>
          <Descriptions.Item label="操作">
            {data.module} / {data.action}
          </Descriptions.Item>
          <Descriptions.Item label="结果">
            <Space>
              <StatusTag status={data.status} />
              <span>耗时 {data.costMs} ms</span>
            </Space>
          </Descriptions.Item>
          {data.status === 0 && (
            <Descriptions.Item label="失败原因">{data.errorMsg}</Descriptions.Item>
          )}
          <Descriptions.Item label="操作人">{data.username || '-'}</Descriptions.Item>
          <Descriptions.Item label="请求">
            <Tag color={METHOD_COLOR[data.requestMethod]}>{data.requestMethod}</Tag>
            {data.requestUri}
          </Descriptions.Item>
          <Descriptions.Item label="处理方法">{data.handler}</Descriptions.Item>
          <Descriptions.Item label="IP">{data.ip}</Descriptions.Item>
          <Descriptions.Item label="浏览器">
            <Typography.Text title={data.userAgent ?? ''}>
              {describeUserAgent(data.userAgent)}
            </Typography.Text>
          </Descriptions.Item>
          <Descriptions.Item label="时间">{formatDateTime(data.createdAt)}</Descriptions.Item>
          <Descriptions.Item label="链路号">
            <Typography.Text copyable>{data.traceId || '-'}</Typography.Text>
          </Descriptions.Item>
          <Descriptions.Item label="请求参数">
            <pre
              style={{
                margin: 0,
                maxHeight: 360,
                overflow: 'auto',
                whiteSpace: 'pre-wrap',
                wordBreak: 'break-all',
              }}
            >
              {prettyJson(data.params)}
            </pre>
          </Descriptions.Item>
        </Descriptions>
      )}
    </Drawer>
  );
}

export default function OperLogPage() {
  const [searchForm] = Form.useForm<SearchValues>();
  const [filters, setFilters] = useState<Filters>({});
  const [paging, setPaging] = useState({ pageNum: 1, pageSize: 10 });
  const [detailId, setDetailId] = useState<string | null>(null);

  const { data, isFetching } = useQuery({
    queryKey: ['monitor', 'oper-logs', filters, paging],
    queryFn: () => operLogApi.page({ ...filters, ...paging }),
    placeholderData: keepPreviousData,
  });

  const columns: TableColumnsType<OperLogView> = [
    { title: '模块', dataIndex: 'module', width: 110 },
    { title: '操作', dataIndex: 'action', width: 110 },
    { title: '操作人', dataIndex: 'username', width: 120, render: (v) => v || '-' },
    {
      title: '请求',
      key: 'request',
      ellipsis: true,
      render: (_, r) => (
        <>
          <Tag color={METHOD_COLOR[r.requestMethod]}>{r.requestMethod}</Tag>
          {r.requestUri}
        </>
      ),
    },
    { title: 'IP', dataIndex: 'ip', width: 130 },
    {
      title: '结果',
      dataIndex: 'status',
      width: 80,
      render: (v: 0 | 1) => <StatusTag status={v} />,
    },
    {
      title: '失败原因',
      dataIndex: 'errorMsg',
      width: 200,
      ellipsis: true,
      render: (v) => v || '-',
    },
    { title: '耗时', dataIndex: 'costMs', width: 90, render: (v: number) => `${v} ms` },
    { title: '时间', dataIndex: 'createdAt', width: 170, render: formatDateTime },
    {
      title: '操作',
      key: 'actions',
      width: 80,
      fixed: 'right',
      render: (_, r) => (
        <Button type="link" size="small" onClick={() => setDetailId(r.id)}>
          详情
        </Button>
      ),
    },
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
        <Form.Item name="module" label="模块">
          <Select
            allowClear
            placeholder="全部"
            style={{ width: 130 }}
            options={OPER_LOG_MODULES.map((m) => ({ label: m, value: m }))}
          />
        </Form.Item>
        <Form.Item name="action" label="操作">
          <Input allowClear placeholder="如 删除" style={{ width: 120 }} />
        </Form.Item>
        <Form.Item name="username" label="操作人">
          <Input allowClear style={{ width: 140 }} />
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
        scroll={{ x: 1300 }}
        pagination={{
          current: paging.pageNum,
          pageSize: paging.pageSize,
          total: data?.total,
          showSizeChanger: true,
          showTotal: (total) => `共 ${total} 条`,
          onChange: (pageNum, pageSize) => setPaging({ pageNum, pageSize }),
        }}
      />

      <OperLogDetail id={detailId} onClose={() => setDetailId(null)} />
    </Card>
  );
}
