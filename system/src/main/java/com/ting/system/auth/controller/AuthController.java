package com.ting.system.auth.controller;

import com.ting.common.core.auth.AuthConstants;
import com.ting.common.core.result.R;
import com.ting.common.security.SecurityUtils;
import com.ting.common.web.ClientIp;
import com.ting.system.auth.AuthProperties;
import com.ting.system.auth.dto.CaptchaResponse;
import com.ting.system.auth.dto.EmailCodeRequest;
import com.ting.system.auth.dto.EmailLoginRequest;
import com.ting.system.auth.dto.LoginClient;
import com.ting.system.auth.dto.LoginRequest;
import com.ting.system.auth.dto.LoginResponse;
import com.ting.system.auth.dto.BindEmailRequest;
import com.ting.system.auth.dto.DeviceAuthorizeRequest;
import com.ting.system.auth.dto.DeviceCodeResponse;
import com.ting.system.auth.dto.CliTokenRequest;
import com.ting.system.auth.dto.DeviceTokenRequest;
import com.ting.system.auth.dto.ChangePasswordRequest;
import com.ting.system.auth.dto.MeResponse;
import com.ting.system.auth.dto.ProfileResponse;
import com.ting.system.auth.dto.ProfileUpdateRequest;
import com.ting.system.auth.service.AccountService;
import com.ting.system.auth.service.AuthService;
import com.ting.system.auth.service.CaptchaService;
import com.ting.system.auth.service.CliBrowserAuthService;
import com.ting.system.auth.service.DeviceAuthService;
import com.ting.system.auth.service.EmailCodeService;
import com.ting.system.oauth.OAuthProperties;
import jakarta.servlet.http.HttpServletRequest;
import jakarta.servlet.http.HttpServletResponse;
import jakarta.validation.Valid;
import lombok.RequiredArgsConstructor;
import org.springframework.http.HttpHeaders;
import org.springframework.http.ResponseCookie;
import org.springframework.web.bind.annotation.GetMapping;
import org.springframework.web.bind.annotation.RequestParam;
import org.springframework.web.bind.annotation.PostMapping;
import org.springframework.web.bind.annotation.PutMapping;
import org.springframework.web.bind.annotation.RequestBody;
import org.springframework.web.bind.annotation.RequestMapping;
import org.springframework.web.bind.annotation.RestController;

import java.io.IOException;
import java.time.Duration;
import org.springframework.web.util.UriComponentsBuilder;

@RestController
@RequestMapping("/auth")
@RequiredArgsConstructor
public class AuthController {

    private final AuthService authService;
    private final AccountService accountService;
    private final DeviceAuthService deviceAuthService;
    private final CliBrowserAuthService cliBrowserAuthService;
    private final OAuthProperties oauthProperties;
    private final CaptchaService captchaService;
    private final EmailCodeService emailCodeService;
    private final AuthProperties properties;

    @GetMapping("/captcha")
    public R<CaptchaResponse> captcha() {
        return R.ok(captchaService.create());
    }


    @PostMapping("/device/code")
    public R<DeviceCodeResponse> deviceCode() {
        return R.ok(deviceAuthService.createCode());
    }

    @PostMapping("/device/token")
    public R<LoginResponse> deviceToken(@Valid @RequestBody DeviceTokenRequest request,
                                        HttpServletRequest httpRequest) {
        return R.ok(deviceAuthService.pollToken(
                request.deviceCode(), ClientIp.of(httpRequest), httpRequest.getHeader(HttpHeaders.USER_AGENT)));
    }


    /**
     * 飞书式 CLI 登录授权：已登录则发 code 跳回本机；未登录则跳前端登录页。
     */
    @GetMapping("/cli/authorize")
    public void cliAuthorize(@RequestParam("redirect_uri") String redirectUri,
                             @RequestParam("state") String state,
                             HttpServletResponse httpResponse) throws IOException {
        cliBrowserAuthService.assertLocalCallback(redirectUri);
        var user = SecurityUtils.currentUser();
        if (user.isEmpty()) {
            String authorizeUrl = UriComponentsBuilder
                    .fromUriString(oauthProperties.getIssuer() + "/auth/cli/authorize")
                    .queryParam("redirect_uri", redirectUri)
                    .queryParam("state", state)
                    .encode()
                    .build()
                    .toUriString();
            httpResponse.sendRedirect(cliBrowserAuthService.buildLoginRedirect(authorizeUrl));
            return;
        }
        String code = cliBrowserAuthService.createCode(user.get(), state, redirectUri);
        String callback = UriComponentsBuilder.fromUriString(redirectUri)
                .queryParam("code", code)
                .queryParam("state", state)
                .build(true)
                .toUriString();
        httpResponse.sendRedirect(callback);
    }

    @PostMapping("/cli/token")
    public R<LoginResponse> cliToken(@Valid @RequestBody CliTokenRequest request,
                                     HttpServletRequest httpRequest) {
        String token = cliBrowserAuthService.exchange(
                request.code(), request.state(), request.redirectUri(),
                ClientIp.of(httpRequest), httpRequest.getHeader(HttpHeaders.USER_AGENT));
        return R.ok(new LoginResponse(token, properties.getMaxLifetime().toSeconds()));
    }

    @PostMapping("/device/authorize")
    public R<Void> deviceAuthorize(@Valid @RequestBody DeviceAuthorizeRequest request) {
        deviceAuthService.authorize(SecurityUtils.requireUser(), request.userCode());
        return R.ok();
    }


    @PostMapping("/login")
    public R<LoginResponse> login(@Valid @RequestBody LoginRequest request,
                                  HttpServletRequest httpRequest, HttpServletResponse httpResponse) {
        String token = authService.login(request, ClientIp.of(httpRequest), httpRequest.getHeader(HttpHeaders.USER_AGENT));
        return R.ok(loginResponse(token, request.clientOrDefault(), httpResponse));
    }

    /** 无论邮箱是否绑定账号都返回成功 */
    @PostMapping("/email-code")
    public R<Void> sendEmailCode(@Valid @RequestBody EmailCodeRequest request) {
        emailCodeService.send(request);
        return R.ok();
    }

    @PostMapping("/login/email")
    public R<LoginResponse> loginByEmail(@Valid @RequestBody EmailLoginRequest request,
                                         HttpServletRequest httpRequest, HttpServletResponse httpResponse) {
        String token = authService.loginByEmail(request, ClientIp.of(httpRequest), httpRequest.getHeader(HttpHeaders.USER_AGENT));
        return R.ok(loginResponse(token, request.clientOrDefault(), httpResponse));
    }

    @PostMapping("/logout")
    public R<Void> logout(HttpServletResponse httpResponse) {
        authService.logout(SecurityUtils.requireUser());
        httpResponse.addHeader(HttpHeaders.SET_COOKIE, tokenCookie("", Duration.ZERO).toString());
        return R.ok();
    }

    @GetMapping("/me")
    public R<MeResponse> me() {
        return R.ok(authService.me(SecurityUtils.requireUser()));
    }

    @GetMapping("/profile")
    public R<ProfileResponse> profile() {
        return R.ok(accountService.profile(SecurityUtils.requireUser()));
    }

    @PutMapping("/profile")
    public R<Void> updateProfile(@Valid @RequestBody ProfileUpdateRequest request) {
        accountService.updateProfile(SecurityUtils.requireUser(), request);
        return R.ok();
    }

    @PutMapping("/password")
    public R<Void> changePassword(@Valid @RequestBody ChangePasswordRequest request) {
        accountService.changePassword(SecurityUtils.requireUser(), request);
        return R.ok();
    }

    /** 绑定/更换邮箱发验证码；始终发往目标邮箱 */
    @PostMapping("/email-code/bind")
    public R<Void> sendBindEmailCode(@Valid @RequestBody EmailCodeRequest request) {
        emailCodeService.sendBind(request);
        return R.ok();
    }

    @PutMapping("/email")
    public R<Void> bindEmail(@Valid @RequestBody BindEmailRequest request) {
        accountService.bindEmail(SecurityUtils.requireUser(), request);
        return R.ok();
    }


    /**
     * 网页端 Token 只放 HttpOnly Cookie，响应体里不出现；CLI 才在响应体返回。
     */
    private LoginResponse loginResponse(String token, LoginClient client, HttpServletResponse httpResponse) {
        long expiresIn = properties.getMaxLifetime().toSeconds();
        if (client == LoginClient.CLI) {
            return new LoginResponse(token, expiresIn);
        }
        httpResponse.addHeader(HttpHeaders.SET_COOKIE, tokenCookie(token, properties.getMaxLifetime()).toString());
        return new LoginResponse(null, expiresIn);
    }

    private ResponseCookie tokenCookie(String value, Duration maxAge) {
        return ResponseCookie.from(AuthConstants.ACCESS_TOKEN_COOKIE, value)
                .httpOnly(true)
                .secure(properties.isCookieSecure())
                .sameSite("Lax")
                .path("/")
                .maxAge(maxAge)
                .build();
    }
}
