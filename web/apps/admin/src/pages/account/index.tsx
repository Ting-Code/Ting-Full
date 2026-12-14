import { SafetyOutlined } from '@ant-design/icons';
import {
  authApi,
  type CaptchaResponse,
  type ChangePasswordRequest,
  type ProfileUpdateRequest,
} from '@app/shared';
import { useMutation, useQuery, useQueryClient, type UseQueryResult } from '@tanstack/react-query';
import { Alert, App, Button, Card, Form, Input, Space, Spin, Tabs, Typography } from 'antd';
import { useEffect, useState } from 'react';
import { ME_QUERY_KEY, useMe } from '../../auth/useMe';

const PASSWORD_RULE = {
  pattern: /^(?=.*[A-Za-z])(?=.*\d).{8,64}$/,
  message: '密码 8-64 位，至少包含字母和数字',
};

const EMAIL_RESEND_SECONDS = 60;

function useCaptcha(scope: string) {
  return useQuery({
    queryKey: ['auth', 'captcha', scope],
    queryFn: authApi.captcha,
    gcTime: 0,
    staleTime: Infinity,
  });
}

function CaptchaInput({ captcha }: { captcha: UseQueryResult<CaptchaResponse> }) {
  return (
    <div style={{ display: 'flex', gap: 8 }}>
      <Form.Item
        name="captchaCode"
        noStyle
        rules={[{ required: true, message: '请输入图形验证码' }]}
      >
        <Input prefix={<SafetyOutlined />} placeholder="图形验证码" maxLength={4} />
      </Form.Item>
      <button
        type="button"
        title="看不清，换一张"
        onClick={() => captcha.refetch()}
        style={{ padding: 0, border: 'none', background: 'none', cursor: 'pointer', flex: 'none' }}
      >
        {captcha.data ? (
          <img src={captcha.data.image} alt="验证码" width={120} height={40} style={{ display: 'block', borderRadius: 6 }} />
        ) : (
          <div style={{ width: 120, height: 40, lineHeight: '40px', textAlign: 'center' }}>加载中</div>
        )}
      </button>
    </div>
  );
}

function ProfileCard() {
  const { message } = App.useApp();
  const queryClient = useQueryClient();
  const [form] = Form.useForm<ProfileUpdateRequest>();
  const profile = useQuery({ queryKey: ['auth', 'profile'], queryFn: authApi.profile });

  useEffect(() => {
    if (profile.data) {
      form.setFieldsValue({
        nickname: profile.data.nickname,
        phone: profile.data.phone ?? undefined,
      });
    }
  }, [profile.data, form]);

  const save = useMutation({
    mutationFn: authApi.updateProfile,
    onSuccess: async () => {
      message.success('资料已保存');
      await queryClient.invalidateQueries({ queryKey: ['auth', 'profile'] });
      await queryClient.invalidateQueries({ queryKey: ME_QUERY_KEY });
    },
    onError: (e) => message.error(e.message),
  });

  if (profile.isPending) {
    return <Spin style={{ display: 'block', padding: 48 }} />;
  }

  return (
    <Card title="基本资料" styles={{ body: { maxWidth: 480 } }}>
      <Form form={form} layout="vertical" onFinish={(values) => save.mutate(values)}>
        <Form.Item label="用户名">
          <Input value={profile.data?.username} disabled />
        </Form.Item>
        <Form.Item
          name="nickname"
          label="显示名"
          rules={[{ required: true, message: '请输入显示名' }]}
        >
          <Input maxLength={64} />
        </Form.Item>
        <Form.Item name="phone" label="手机号">
          <Input maxLength={32} />
        </Form.Item>
        <Button type="primary" htmlType="submit" loading={save.isPending}>
          保存
        </Button>
      </Form>
    </Card>
  );
}

function PasswordCard({ force }: { force: boolean }) {
  const { message } = App.useApp();
  const queryClient = useQueryClient();
  const [form] = Form.useForm<ChangePasswordRequest & { confirm: string }>();

  const save = useMutation({
    mutationFn: (body: ChangePasswordRequest) => authApi.changePassword(body),
    onSuccess: async () => {
      message.success(force ? '密码已修改，可以继续使用' : '密码已修改，其他端需重新登录');
      form.resetFields();
      await queryClient.invalidateQueries({ queryKey: ME_QUERY_KEY });
      await queryClient.invalidateQueries({ queryKey: ['auth', 'profile'] });
    },
    onError: (e) => message.error(e.message),
  });

  return (
    <Card title="修改密码" styles={{ body: { maxWidth: 480 } }}>
      {force && (
        <Alert
          type="warning"
          showIcon
          style={{ marginBottom: 16 }}
          message="管理员为你设置了初始密码或重置了密码，请先修改后再使用系统。"
        />
      )}
      <Form
        form={form}
        layout="vertical"
        onFinish={(values) =>
          save.mutate({ oldPassword: values.oldPassword, newPassword: values.newPassword })
        }
      >
        <Form.Item
          name="oldPassword"
          label="当前密码"
          rules={[{ required: true, message: '请输入当前密码' }]}
        >
          <Input.Password autoComplete="current-password" />
        </Form.Item>
        <Form.Item
          name="newPassword"
          label="新密码"
          rules={[{ required: true, message: '请输入新密码' }, PASSWORD_RULE]}
        >
          <Input.Password autoComplete="new-password" />
        </Form.Item>
        <Form.Item
          name="confirm"
          label="确认新密码"
          dependencies={['newPassword']}
          rules={[
            { required: true, message: '请再输入一次' },
            ({ getFieldValue }) => ({
              validator: (_, value) =>
                !value || value === getFieldValue('newPassword')
                  ? Promise.resolve()
                  : Promise.reject(new Error('两次输入不一致')),
            }),
          ]}
        >
          <Input.Password autoComplete="new-password" />
        </Form.Item>
        <Button type="primary" htmlType="submit" loading={save.isPending}>
          修改密码
        </Button>
      </Form>
    </Card>
  );
}

function EmailCard() {
  const { message } = App.useApp();
  const queryClient = useQueryClient();
  const [form] = Form.useForm<{ email: string; captchaCode: string; code: string }>();
  const captcha = useCaptcha('bind-email');
  const profile = useQuery({ queryKey: ['auth', 'profile'], queryFn: authApi.profile });
  const [cooldown, setCooldown] = useState(0);

  useEffect(() => {
    if (cooldown <= 0) return;
    const t = window.setTimeout(() => setCooldown((c) => c - 1), 1000);
    return () => window.clearTimeout(t);
  }, [cooldown]);

  useEffect(() => {
    if (profile.data?.email) {
      form.setFieldValue('email', profile.data.email);
    }
  }, [profile.data, form]);

  const sendCode = useMutation({
    mutationFn: authApi.sendBindEmailCode,
    onSuccess: () => {
      message.success('验证码已发送（开发环境看 system 日志）');
      setCooldown(EMAIL_RESEND_SECONDS);
      form.setFieldValue('captchaCode', '');
      captcha.refetch();
    },
    onError: (e) => {
      message.error(e.message);
      captcha.refetch();
    },
  });

  const bind = useMutation({
    mutationFn: authApi.bindEmail,
    onSuccess: async () => {
      message.success('邮箱已更新');
      form.setFieldValue('code', '');
      await queryClient.invalidateQueries({ queryKey: ['auth', 'profile'] });
      await queryClient.invalidateQueries({ queryKey: ME_QUERY_KEY });
    },
    onError: (e) => message.error(e.message),
  });

  return (
    <Card title="邮箱" styles={{ body: { maxWidth: 480 } }}>
      <Typography.Paragraph type="secondary">
        当前邮箱：{profile.data?.email || '未绑定'}。更换时向新邮箱发验证码。
      </Typography.Paragraph>
      <Form
        form={form}
        layout="vertical"
        onFinish={(values) => bind.mutate({ email: values.email.trim(), code: values.code.trim() })}
      >
        <Form.Item
          name="email"
          label="邮箱"
          rules={[
            { required: true, message: '请输入邮箱' },
            { type: 'email', message: '邮箱格式不正确' },
          ]}
        >
          <Input maxLength={128} />
        </Form.Item>
        <Form.Item label="图形验证码" required>
          <CaptchaInput captcha={captcha} />
        </Form.Item>
        <Form.Item label="邮箱验证码" required>
          <Space.Compact style={{ width: '100%' }}>
            <Form.Item
              name="code"
              noStyle
              rules={[
                { required: true, message: '请输入邮箱验证码' },
                { pattern: /^\d{6}$/, message: '验证码为 6 位数字' },
              ]}
            >
              <Input placeholder="6 位数字" maxLength={6} />
            </Form.Item>
            <Button
              disabled={cooldown > 0 || sendCode.isPending}
              loading={sendCode.isPending}
              onClick={() => {
                const email = form.getFieldValue('email')?.trim();
                const captchaCode = form.getFieldValue('captchaCode')?.trim();
                if (!email) {
                  form.setFields([{ name: 'email', errors: ['请输入邮箱'] }]);
                  return;
                }
                if (!captchaCode) {
                  form.setFields([{ name: 'captchaCode', errors: ['请输入图形验证码'] }]);
                  return;
                }
                if (!captcha.data) {
                  message.warning('图形验证码加载中');
                  return;
                }
                sendCode.mutate({ email, captchaCode, captchaId: captcha.data.captchaId });
              }}
            >
              {cooldown > 0 ? `${cooldown}s` : '发送验证码'}
            </Button>
          </Space.Compact>
        </Form.Item>
        <Button type="primary" htmlType="submit" loading={bind.isPending}>
          保存邮箱
        </Button>
      </Form>
    </Card>
  );
}

export default function AccountPage() {
  const { data: me } = useMe();
  const force = !!me?.user.passwordExpired;
  const [tab, setTab] = useState(force ? 'password' : 'profile');

  useEffect(() => {
    if (force) {
      setTab('password');
    }
  }, [force]);

  return (
    <div>
      <Typography.Title level={4} style={{ marginTop: 0 }}>
        个人中心
      </Typography.Title>
      <Tabs
        activeKey={tab}
        onChange={setTab}
        items={
          force
            ? [{ key: 'password', label: '修改密码', children: <PasswordCard force /> }]
            : [
                { key: 'profile', label: '基本资料', children: <ProfileCard /> },
                { key: 'password', label: '修改密码', children: <PasswordCard force={false} /> },
                { key: 'email', label: '邮箱', children: <EmailCard /> },
              ]
        }
      />
    </div>
  );
}
