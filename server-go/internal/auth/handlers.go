package auth

import (
	"net/http"
	"net/url"
	"strings"

	"ting/server/internal/httpx"
	"ting/server/internal/security"
)

type loginRequest struct {
	Username    string `json:"username"`
	Password    string `json:"password"`
	CaptchaID   string `json:"captchaId"`
	CaptchaCode string `json:"captchaCode"`
	Client      string `json:"client"`
}

type emailLoginRequest struct {
	Email  string `json:"email"`
	Code   string `json:"code"`
	Client string `json:"client"`
}

type emailCodeRequest struct {
	Email       string `json:"email"`
	CaptchaID   string `json:"captchaId"`
	CaptchaCode string `json:"captchaCode"`
}

type profileUpdateRequest struct {
	Nickname string `json:"nickname"`
	Phone    string `json:"phone"`
}

type changePasswordRequest struct {
	OldPassword string `json:"oldPassword"`
	NewPassword string `json:"newPassword"`
}

type bindEmailRequest struct {
	Email string `json:"email"`
	Code  string `json:"code"`
}

type deviceAuthorizeRequest struct {
	UserCode string `json:"userCode"`
}

type deviceTokenRequest struct {
	DeviceCode string `json:"deviceCode"`
}

type cliTokenRequest struct {
	Code        string `json:"code"`
	State       string `json:"state"`
	RedirectURI string `json:"redirectUri"`
}

func normalizeClient(c string) string {
	if strings.EqualFold(strings.TrimSpace(c), ClientCLI) {
		return ClientCLI
	}
	return ClientWeb
}

func (s *Service) Captcha(w http.ResponseWriter, r *http.Request) (any, error) {
	return s.newCaptcha(r.Context())
}

func (s *Service) Login(w http.ResponseWriter, r *http.Request) (any, error) {
	var req loginRequest
	if err := httpx.Decode(r, &req); err != nil {
		return nil, err
	}
	var c httpx.Checker
	c.Required("username", req.Username, "请输入用户名").MaxLen("username", req.Username, 64, "用户名过长")
	c.Required("password", req.Password, "请输入密码").MaxLen("password", req.Password, 128, "密码过长")
	c.Required("captchaId", req.CaptchaID, "验证码已失效，请刷新")
	c.Required("captchaCode", req.CaptchaCode, "请输入验证码")
	if err := c.Err(); err != nil {
		return nil, err
	}
	client := normalizeClient(req.Client)
	username := strings.TrimSpace(req.Username)
	at := newAttempt(r, username, typePassword, client)
	a, err := s.passwordLogin(r.Context(), &req, username)
	return s.finish(w, r, at, a, err)
}

func (s *Service) LoginByEmail(w http.ResponseWriter, r *http.Request) (any, error) {
	var req emailLoginRequest
	if err := httpx.Decode(r, &req); err != nil {
		return nil, err
	}
	var c httpx.Checker
	c.Required("email", req.Email, "请输入邮箱").Check(httpx.ValidEmail(strings.TrimSpace(req.Email)), "email", "邮箱格式不正确")
	c.MaxLen("email", req.Email, 128, "邮箱过长")
	c.Required("code", req.Code, "请输入邮箱验证码").Check(httpx.SixDigits(req.Code), "code", "验证码是 6 位数字")
	if err := c.Err(); err != nil {
		return nil, err
	}
	email := normalizeEmail(req.Email)
	client := normalizeClient(req.Client)
	at := newAttempt(r, email, typeEmail, client)
	a, err := s.emailLogin(r.Context(), email, req.Code)
	return s.finish(w, r, at, a, err)
}

func (s *Service) SendEmailCode(w http.ResponseWriter, r *http.Request) (any, error) {
	var req emailCodeRequest
	if err := httpx.Decode(r, &req); err != nil {
		return nil, err
	}
	var c httpx.Checker
	c.Required("email", req.Email, "请输入邮箱").Check(httpx.ValidEmail(strings.TrimSpace(req.Email)), "email", "邮箱格式不正确")
	c.MaxLen("email", req.Email, 128, "邮箱过长")
	c.Required("captchaId", req.CaptchaID, "验证码已失效，请刷新")
	c.Required("captchaCode", req.CaptchaCode, "请输入图形验证码")
	if err := c.Err(); err != nil {
		return nil, err
	}
	return nil, s.sendLoginCode(r.Context(), &req)
}

func (s *Service) Logout(w http.ResponseWriter, r *http.Request) (any, error) {
	p := security.MustUser(r)
	_ = s.sessions.Revoke(r.Context(), p.UserID, p.TokenHash)
	s.guard.SetTokenCookie(w, "", 0)
	return nil, nil
}

func (s *Service) Me(w http.ResponseWriter, r *http.Request) (any, error) {
	return s.me(r.Context(), security.MustUser(r))
}

func (s *Service) Profile(w http.ResponseWriter, r *http.Request) (any, error) {
	return s.profile(r.Context(), security.MustUser(r).UserID)
}

func (s *Service) UpdateProfile(w http.ResponseWriter, r *http.Request) (any, error) {
	var req profileUpdateRequest
	if err := httpx.Decode(r, &req); err != nil {
		return nil, err
	}
	var c httpx.Checker
	c.Required("nickname", req.Nickname, "请输入显示名").MaxLen("nickname", req.Nickname, 64, "显示名最多 64 个字")
	c.MaxLen("phone", req.Phone, 32, "手机号最多 32 位")
	if err := c.Err(); err != nil {
		return nil, err
	}
	p := security.MustUser(r)
	_, err := s.db.ExecContext(r.Context(), "UPDATE sys_user SET nickname = ?, phone = ?, updated_by = ? WHERE id = ? AND deleted = 0",
		strings.TrimSpace(req.Nickname), httpx.BlankToNil(req.Phone), p.UserID, p.UserID)
	if err != nil {
		return nil, err
	}
	s.perms.Evict(r.Context(), p.UserID)
	return nil, nil
}

func (s *Service) ChangePassword(w http.ResponseWriter, r *http.Request) (any, error) {
	var req changePasswordRequest
	if err := httpx.Decode(r, &req); err != nil {
		return nil, err
	}
	var c httpx.Checker
	c.Required("oldPassword", req.OldPassword, "请输入当前密码")
	c.Required("newPassword", req.NewPassword, "请输入新密码").
		Check(security.ValidPassword(req.NewPassword), "newPassword", security.PasswordRuleMsg)
	if err := c.Err(); err != nil {
		return nil, err
	}
	return nil, s.changePassword(r.Context(), security.MustUser(r), req.OldPassword, req.NewPassword)
}

func (s *Service) SendBindEmailCode(w http.ResponseWriter, r *http.Request) (any, error) {
	var req emailCodeRequest
	if err := httpx.Decode(r, &req); err != nil {
		return nil, err
	}
	var c httpx.Checker
	c.Required("email", req.Email, "请输入邮箱").Check(httpx.ValidEmail(strings.TrimSpace(req.Email)), "email", "邮箱格式不正确")
	c.MaxLen("email", req.Email, 128, "邮箱过长")
	c.Required("captchaId", req.CaptchaID, "验证码已失效，请刷新")
	c.Required("captchaCode", req.CaptchaCode, "请输入图形验证码")
	if err := c.Err(); err != nil {
		return nil, err
	}
	return nil, s.sendBindCode(r.Context(), &req)
}

func (s *Service) BindEmail(w http.ResponseWriter, r *http.Request) (any, error) {
	var req bindEmailRequest
	if err := httpx.Decode(r, &req); err != nil {
		return nil, err
	}
	var c httpx.Checker
	c.Required("email", req.Email, "请输入邮箱").Check(httpx.ValidEmail(strings.TrimSpace(req.Email)), "email", "邮箱格式不正确")
	c.MaxLen("email", req.Email, 128, "邮箱过长")
	c.Required("code", req.Code, "请输入邮箱验证码").Check(httpx.SixDigits(req.Code), "code", "验证码为 6 位数字")
	if err := c.Err(); err != nil {
		return nil, err
	}
	return nil, s.bindEmail(r.Context(), security.MustUser(r), normalizeEmail(req.Email), req.Code)
}

func (s *Service) DeviceCode(w http.ResponseWriter, r *http.Request) (any, error) {
	return s.createDeviceCode(r.Context())
}

func (s *Service) DeviceToken(w http.ResponseWriter, r *http.Request) (any, error) {
	var req deviceTokenRequest
	if err := httpx.Decode(r, &req); err != nil {
		return nil, err
	}
	if httpx.Blank(req.DeviceCode) {
		return nil, httpx.Invalid("deviceCode", "缺少 device_code")
	}
	return s.pollDeviceToken(r.Context(), r, req.DeviceCode)
}

func (s *Service) DeviceAuthorize(w http.ResponseWriter, r *http.Request) (any, error) {
	var req deviceAuthorizeRequest
	if err := httpx.Decode(r, &req); err != nil {
		return nil, err
	}
	var c httpx.Checker
	c.Required("userCode", req.UserCode, "请输入设备码").MaxLen("userCode", req.UserCode, 32, "设备码过长")
	if err := c.Err(); err != nil {
		return nil, err
	}
	return nil, s.authorizeDevice(r.Context(), security.MustUser(r), req.UserCode)
}

// CLIAuthorize 飞书式 CLI 登录：已登录则发 code 跳回本机；未登录则跳前端登录页。
func (s *Service) CLIAuthorize(w http.ResponseWriter, r *http.Request) {
	redirectURI := r.URL.Query().Get("redirect_uri")
	state := r.URL.Query().Get("state")
	if err := checkLocalCallback(redirectURI); err != nil {
		httpx.Fail(w, r, err)
		return
	}
	if httpx.Blank(state) {
		httpx.Fail(w, r, httpx.BadRequest("缺少 state"))
		return
	}
	p := security.FromContext(r.Context())
	if p == nil {
		http.Redirect(w, r, s.cliLoginRedirect(redirectURI, state), http.StatusFound)
		return
	}
	code, err := s.createCLICode(r.Context(), p.UserID, state, redirectURI)
	if err != nil {
		httpx.Fail(w, r, err)
		return
	}
	u, err := url.Parse(redirectURI)
	if err != nil {
		httpx.Fail(w, r, httpx.BadRequest("redirect_uri 无效"))
		return
	}
	q := u.Query()
	q.Set("code", code)
	q.Set("state", state)
	u.RawQuery = q.Encode()
	http.Redirect(w, r, u.String(), http.StatusFound)
}

func (s *Service) CLIToken(w http.ResponseWriter, r *http.Request) (any, error) {
	var req cliTokenRequest
	if err := httpx.Decode(r, &req); err != nil {
		return nil, err
	}
	var c httpx.Checker
	c.Required("code", req.Code, "不能为空")
	c.Required("state", req.State, "不能为空")
	c.Required("redirectUri", req.RedirectURI, "不能为空")
	if err := c.Err(); err != nil {
		return nil, err
	}
	token, err := s.exchangeCLICode(r.Context(), r, &req)
	if err != nil {
		return nil, err
	}
	return LoginResponse{Token: token, ExpiresInSeconds: s.maxLifetimeSeconds()}, nil
}