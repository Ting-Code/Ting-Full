import { ArrowLeftOutlined, CopyOutlined, EyeOutlined } from '@ant-design/icons';
import { ApiError, docApi, PERMS, publicPageUrl } from '@app/shared';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { App, Button, Card, Col, Form, Input, Result, Row, Space, Spin, Typography } from 'antd';
import { useEffect, useMemo, useState } from 'react';
import { useNavigate, useSearchParams } from 'react-router';
import Auth from '../../../auth/Auth';
import { formatDateTime } from '../../../lib/format';

export default function DocEditPage() {
  const [params] = useSearchParams();
  const id = params.get('id') ?? '';
  const navigate = useNavigate();
  const queryClient = useQueryClient();
  const { message, modal } = App.useApp();
  const [form] = Form.useForm<{ title: string; body: string; version: number }>();
  const [previewHtml, setPreviewHtml] = useState('');

  const detail = useQuery({
    queryKey: ['doc', 'detail', id],
    queryFn: () => docApi.get(id),
    enabled: !!id,
  });

  useEffect(() => {
    if (detail.data) {
      form.setFieldsValue({
        title: detail.data.title,
        body: detail.data.body ?? '',
        version: detail.data.version,
      });
      setPreviewHtml(detail.data.body ?? '');
    }
  }, [detail.data, form]);

  const publicUrl = useMemo(
    () => (detail.data?.publicPath ? publicPageUrl(detail.data.publicPath) : ''),
    [detail.data],
  );

  const refreshDoc = (doc: NonNullable<typeof detail.data>) => {
    form.setFieldsValue({ title: doc.title, body: doc.body ?? '', version: doc.version });
    setPreviewHtml(doc.body ?? '');
    queryClient.setQueryData(['doc', 'detail', id], doc);
    queryClient.invalidateQueries({ queryKey: ['doc', 'mine'] });
  };

  const save = useMutation({
    mutationFn: (values: { title: string; body: string; version: number }) => docApi.update(id, values),
    onSuccess: (doc) => {
      message.success(`已保存，版本 ${doc.version}`);
      refreshDoc(doc);
    },
    onError: (error) => {
      if (error instanceof ApiError && error.code === 409) {
        modal.confirm({
          title: '版本冲突',
          content: '页面已被其他会话更新，是否刷新为最新内容？',
          okText: '刷新',
          onOk: async () => {
            const fresh = await detail.refetch();
            if (fresh.data) refreshDoc(fresh.data);
          },
        });
        return;
      }
      message.error(error.message);
    },
  });

  const copyLink = async () => {
    if (!publicUrl) return;
    try {
      await navigator.clipboard.writeText(publicUrl);
      message.success('公开链接已复制');
    } catch {
      message.info(publicUrl);
    }
  };

  if (!id) {
    return (
      <Result
        status="warning"
        title="未指定页面"
        extra={<Button onClick={() => navigate('/doc/mine')}>回我的页面</Button>}
      />
    );
  }

  if (detail.isPending) {
    return (
      <div style={{ display: 'grid', placeItems: 'center', minHeight: 240 }}>
        <Spin size="large" />
      </div>
    );
  }

  if (detail.isError) {
    return (
      <Result
        status="error"
        title="无法打开页面"
        subTitle={detail.error.message}
        extra={<Button onClick={() => navigate('/doc/mine')}>回我的页面</Button>}
      />
    );
  }

  const doc = detail.data!;

  return (
    <Card
      title={
        <Space>
          <Button type="text" icon={<ArrowLeftOutlined />} onClick={() => navigate('/doc/mine')} />
          <span>编辑 HTML 页</span>
        </Space>
      }
      extra={
        <Space wrap>
          <Typography.Text type="secondary">
            版本 {doc.version} · {formatDateTime(doc.updatedAt)}
          </Typography.Text>
          <Typography.Link href={publicUrl} target="_blank" rel="noreferrer">
            {doc.publicPath}
          </Typography.Link>
          <Button icon={<CopyOutlined />} onClick={copyLink}>
            复制链接
          </Button>
          <Button
            icon={<EyeOutlined />}
            onClick={() => setPreviewHtml(form.getFieldValue('body') ?? '')}
          >
            预览
          </Button>
          <Auth code={PERMS.doc.update}>
            <Button type="primary" loading={save.isPending} onClick={() => form.submit()}>
              保存
            </Button>
          </Auth>
        </Space>
      }
    >
      <Form
        form={form}
        layout="vertical"
        onFinish={(values) => save.mutate(values)}
        initialValues={{ title: doc.title, body: doc.body ?? '', version: doc.version }}
      >
        <Form.Item name="version" hidden>
          <Input />
        </Form.Item>
        <Form.Item name="title" label="标题" rules={[{ required: true, message: '请填写标题' }]}>
          <Input maxLength={200} />
        </Form.Item>
        <Row gutter={16}>
          <Col xs={24} lg={12}>
            <Form.Item
              name="body"
              label="HTML 源码"
              rules={[{ required: true, message: '请填写 HTML' }]}
              extra="保存后通过公开链接整页输出；预览用 sandbox iframe，不必先保存。"
            >
              <Input.TextArea
                rows={22}
                style={{ fontFamily: 'ui-monospace, SFMono-Regular, Menlo, Consolas, monospace' }}
                spellCheck={false}
              />
            </Form.Item>
          </Col>
          <Col xs={24} lg={12}>
            <div style={{ marginBottom: 8, fontWeight: 500 }}>页内预览</div>
            <iframe
              title="preview"
              sandbox="allow-scripts allow-forms"
              srcDoc={previewHtml || '<!DOCTYPE html><html><body><p>点击「预览」查看当前编辑内容</p></body></html>'}
              style={{
                width: '100%',
                height: 480,
                border: '1px solid var(--ant-color-border)',
                borderRadius: 8,
                background: 'var(--ant-color-bg-container)',
              }}
            />
          </Col>
        </Row>
      </Form>
    </Card>
  );
}
