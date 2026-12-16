import { authApi } from '@app/shared';
import { useMutation } from '@tanstack/react-query';
import { App, Button, Card, Form, Input, Typography } from 'antd';
import { useEffect } from 'react';
import { useSearchParams } from 'react-router';

export default function DeviceAuthorizePage() {
  const { message } = App.useApp();
  const [form] = Form.useForm<{ userCode: string }>();
  const [params] = useSearchParams();

  useEffect(() => {
    const code = (params.get('userCode') || params.get('code') || '').trim();
    if (code) {
      form.setFieldsValue({ userCode: code.toUpperCase() });
    }
  }, [params, form]);

  const authorize = useMutation({
    mutationFn: authApi.authorizeDevice,
    onSuccess: () => {
      message.success('已授权，请回到命令行继续');
      form.resetFields();
    },
    onError: (error) => message.error(error.message),
  });

  return (
    <div style={{ maxWidth: 480 }}>
      <Typography.Title level={4} style={{ marginTop: 0 }}>
        设备授权
      </Typography.Title>
      <Typography.Paragraph type="secondary">
        命令行执行 <Typography.Text code>ting login</Typography.Text> 或未登录时调用 publish
        等命令，会自动打开本页。确认后，CLI 才能以你的账号调用有权限的接口。
      </Typography.Paragraph>
      <Card>
        <Form
          form={form}
          layout="vertical"
          onFinish={(values) => authorize.mutate({ userCode: values.userCode.trim() })}
        >
          <Form.Item
            name="userCode"
            label="设备码"
            rules={[{ required: true, message: '请输入设备码' }]}
          >
            <Input
              placeholder="例如 ABCD-1234"
              maxLength={16}
              autoComplete="off"
              style={{ textTransform: 'uppercase', letterSpacing: 2, fontSize: 18 }}
            />
          </Form.Item>
          <Button type="primary" htmlType="submit" loading={authorize.isPending} block>
            确认授权
          </Button>
        </Form>
      </Card>
    </div>
  );
}
