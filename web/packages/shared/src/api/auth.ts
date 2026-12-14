import { http } from '../http';
import type {
  BindEmailRequest,
  CaptchaResponse,
  ChangePasswordRequest,
  DeviceAuthorizeRequest,
  EmailCodeRequest,
  EmailLoginRequest,
  LoginRequest,
  LoginResponse,
  MeResponse,
  ProfileResponse,
  ProfileUpdateRequest,
} from '../types';

const base = '/system/auth';

export const authApi = {
  captcha: () => http.get<CaptchaResponse>(`${base}/captcha`),
  login: (body: LoginRequest) => http.post<LoginResponse>(`${base}/login`, body),
  /** 邮箱未绑定账号也返回成功，不暴露邮箱是否注册 */
  sendEmailCode: (body: EmailCodeRequest) => http.post<void>(`${base}/email-code`, body),
  loginByEmail: (body: EmailLoginRequest) => http.post<LoginResponse>(`${base}/login/email`, body),
  logout: () => http.post<void>(`${base}/logout`),
  me: () => http.get<MeResponse>(`${base}/me`),
  profile: () => http.get<ProfileResponse>(`${base}/profile`),
  updateProfile: (body: ProfileUpdateRequest) => http.put<void>(`${base}/profile`, body),
  changePassword: (body: ChangePasswordRequest) => http.put<void>(`${base}/password`, body),
  sendBindEmailCode: (body: EmailCodeRequest) => http.post<void>(`${base}/email-code/bind`, body),
  bindEmail: (body: BindEmailRequest) => http.put<void>(`${base}/email`, body),
  authorizeDevice: (body: DeviceAuthorizeRequest) => http.post<void>(`${base}/device/authorize`, body),
};
