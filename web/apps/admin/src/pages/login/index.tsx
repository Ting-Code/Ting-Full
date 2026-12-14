import { LockOutlined, MailOutlined, SafetyOutlined, UserOutlined } from '@ant-design/icons';
import { authApi, type CaptchaResponse, type LoginRequest } from '@app/shared';
import { useMutation, useQuery, useQueryClient, type UseQueryResult } from '@tanstack/react-query';
import { App, Button, Card, Form, Input, Tabs, Typography } from 'antd';
import { useEffect, useState } from 'react';
import { useNavigate, useSearchParams } from 'react-router';
import { ME_QUERY_KEY } from '../../auth/useMe';

type PasswordForm = Pick<LoginRequest, 'username' | 'password' | 'captchaCode'>;
type EmailForm = { email: string; captchaCode: string; code: string };

const EMAIL_RESEND_SECONDS = 60;

/**
 * 只接受站内相对路径，或本机网关绝对地址（OAuth 授权回跳）。
 * 防开放重定向：外站域名一律丢掉。
 */
function safeRedirect(value: string | null) {
  if (!value) {
    return '/';
  }
  if (value.startsWith('/') && !value.startsWith('//')) {
    return value;
  }
  try {
    const url = new URL(value);
    const allowed = new Set([window.location.origin, 'http://127.0.0.1:8080', 'http://localhost:8080']);
    if (allowed.has(url.origin) && url.pathname.startsWith('/api/')) {
      return `${url.pathname}${url.search}${url.hash}`;
    }
  } catch {
    // ignore
  }
  return '/';
}

function useCaptcha(scope: string) {
  return useQuery({
    queryKey: ['auth', 'captcha', scope],
    queryFn: authApi.captcha,
    gcTime: 0,
    staleTime: Infinity,
  });
}

function useLoginSuccess() {
  const navigate = useNavigate();
  const [params] = useSearchParams();
  const queryClient = useQueryClient();
  const { message } = App.useApp();
  return () => {
    queryClient.removeQueries({ queryKey: ME_QUERY_KEY });
    message.success('登录成功');
    const target = safeRedirect(params.get('redirect'));
    // OAuth 授权地址走整页跳转，避免被前端路由吃掉
    if (target.startsWith('/api/')) {
      window.location.replace(target);
      return;
    }
    navigate(target, { replace: true });
  };
}

const CAPTCHA_REQUIRED = '请输入图形验证码';

function CaptchaField({
  captcha,
  required = true,
}: {
  captcha: UseQueryResult<CaptchaResponse>;
  required?: boolean;
}) {
  return (
    <Form.Item>
      <div style={{ display: 'flex', gap: 8 }}>
        <Form.Item
          name="captchaCode"
          noStyle
          rules={required ? [{ required: true, message: CAPTCHA_REQUIRED }] : []}
        >
          <Input prefix={<SafetyOutlined />} placeholder="图形验证码" maxLength={4} />
        </Form.Item>
        <button
          type="button"
          title="看不清，换一张"
          onClick={() => captcha.refetch()}
          style={{
            padding: 0,
            border: 'none',
            background: 'none',
            cursor: 'pointer',
            flex: 'none',
          }}
        >
          {captcha.data ? (
            <img
              src={captcha.data.image}
              alt="验证码"
              width={120}
              height={40}
              style={{ display: 'block', borderRadius: 6 }}
            />
          ) : (
            <div style={{ width: 120, height: 40, lineHeight: '40px', textAlign: 'center' }}>
              {captcha.isError ? '点击重试' : '加载中'}
            </div>
          )}
        </button>
      </div>
    </Form.Item>
  );
}

function PasswordLogin() {
  const [form] = Form.useForm<PasswordForm>();
  const { message } = App.useApp();
  const captcha = useCaptcha('password');
  const onSuccess = useLoginSuccess();

  const login = useMutation({
    mutationFn: authApi.login,
    onSuccess,
    onError: (error) => {
      message.error(error.message);
      form.setFieldValue('captchaCode', '');
      captcha.refetch();
    },
  });

  const onFinish = (values: PasswordForm) => {
    if (!captcha.data) {
      return;
    }
    login.mutate({ ...values, captchaId: captcha.data.captchaId, client: 'WEB' });
  };

  return (
    <Form form={form} size="large" onFinish={onFinish} autoComplete="on">
      <Form.Item name="username" rules={[{ required: true, message: '请输入用户名' }]}>
        <Input prefix={<UserOutlined />} placeholder="用户名" autoComplete="username" />
      </Form.Item>
      <Form.Item name="password" rules={[{ required: true, message: '请输入密码' }]}>
        <Input.Password
          prefix={<LockOutlined />}
          placeholder="密码"
          autoComplete="current-password"
        />
      </Form.Item>
      <CaptchaField captcha={captcha} />
      <Form.Item style={{ marginBottom: 0 }}>
        <Button type="primary" htmlType="submit" block loading={login.isPending}>
          登录
        </Button>
      </Form.Item>
    </Form>
  );
}

/**
 * 图形验证码只在「获取验证码」时校验，防止被人拿来刷邮件；登录只需要邮箱验证码。60 秒内不能重发。
 */
function EmailLogin() {
  const [form] = Form.useForm<EmailForm>();
  const { message } = App.useApp();
  const captcha = useCaptcha('email');
  const onSuccess = useLoginSuccess();
  const [countdown, setCountdown] = useState(0);

  useEffect(() => {
    if (countdown <= 0) {
      return;
    }
    const timer = setTimeout(() => setCountdown((s) => s - 1), 1000);
    return () => clearTimeout(timer);
  }, [countdown]);

  const sendCode = useMutation({
    mutationFn: authApi.sendEmailCode,
    onSuccess: () => {
      message.success('如果该邮箱已绑定账号，验证码已发送，5 分钟内有效');
      setCountdown(EMAIL_RESEND_SECONDS);
    },
    onError: (error) => message.error(error.message),
    onSettled: () => {
      form.setFieldValue('captchaCode', '');
      captcha.refetch();
    },
  });

  const login = useMutation({
    mutationFn: authApi.loginByEmail,
    onSuccess,
    onError: (error) => message.error(error.message),
  });

  const onSend = () => {
    form
      .validateFields(['email'])
      .then(({ email }) => {
        const captchaCode = form.getFieldValue('captchaCode')?.trim();
        if (!captchaCode) {
          form.setFields([{ name: 'captchaCode', errors: [CAPTCHA_REQUIRED] }]);
          return;
        }
        if (captcha.data) {
          sendCode.mutate({ email, captchaCode, captchaId: captcha.data.captchaId });
        }
      })
      .catch(() => {
        // 校验失败时表单已标红，不用额外提示
      });
  };

  return (
    <Form
      form={form}
      size="large"
      onFinish={(values) => login.mutate({ email: values.email, code: values.code, client: 'WEB' })}
    >
      <Form.Item
        name="email"
        rules={[
          { required: true, message: '请输入邮箱' },
          { type: 'email', message: '邮箱格式不正确' },
        ]}
      >
        <Input prefix={<MailOutlined />} placeholder="邮箱" autoComplete="email" />
      </Form.Item>
      <CaptchaField captcha={captcha} required={false} />
      <Form.Item>
        <div style={{ display: 'flex', gap: 8 }}>
          <Form.Item
            name="code"
            noStyle
            rules={[
              { required: true, message: '请输入邮箱验证码' },
              { pattern: /^\d{6}$/, message: '验证码是 6 位数字' },
            ]}
          >
            <Input
              prefix={<SafetyOutlined />}
              placeholder="邮箱验证码"
              maxLength={6}
              autoComplete="one-time-code"
            />
          </Form.Item>
          <Button
            style={{ width: 120, flex: 'none' }}
            disabled={countdown > 0}
            loading={sendCode.isPending}
            onClick={onSend}
          >
            {countdown > 0 ? `${countdown} 秒后重发` : '获取验证码'}
          </Button>
        </div>
      </Form.Item>
      <Form.Item style={{ marginBottom: 0 }}>
        <Button type="primary" htmlType="submit" block loading={login.isPending}>
          登录
        </Button>
      </Form.Item>
    </Form>
  );
}

export default function LoginPage() {
  return (
    <div
      style={{
        minHeight: '100%',
        display: 'grid',
        placeItems: 'center',
        background: 'linear-gradient(135deg, #e6f4ff 0%, #f5f5f5 60%)',
      }}
    >
      <Card style={{ width: 400 }}>
        <Typography.Title level={3} style={{ textAlign: 'center', marginTop: 0 }}>
          企业管理后台
        </Typography.Title>
        <Tabs
          centered
          items={[
            { key: 'password', label: '账号密码', children: <PasswordLogin /> },
            { key: 'email', label: '邮箱验证码', children: <EmailLogin /> },
          ]}
        />
      </Card>
    </div>
  );
}
