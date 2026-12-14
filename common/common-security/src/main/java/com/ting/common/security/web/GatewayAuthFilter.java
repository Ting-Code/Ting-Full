package com.ting.common.security.web;

import com.ting.common.core.auth.AuthConstants;
import com.ting.common.core.auth.GatewaySigner;
import com.ting.common.core.result.ErrorCode;
import com.ting.common.security.LoginUser;
import com.ting.common.security.LoginUserLoader;
import com.ting.common.security.SecurityProperties;
import jakarta.servlet.FilterChain;
import jakarta.servlet.ServletException;
import jakarta.servlet.http.HttpServletRequest;
import jakarta.servlet.http.HttpServletResponse;
import lombok.extern.slf4j.Slf4j;
import org.springframework.security.authentication.UsernamePasswordAuthenticationToken;
import org.springframework.security.core.GrantedAuthority;
import org.springframework.security.core.authority.SimpleGrantedAuthority;
import org.springframework.security.core.context.SecurityContext;
import org.springframework.security.core.context.SecurityContextHolder;
import org.springframework.util.StringUtils;
import org.springframework.web.filter.OncePerRequestFilter;

import java.io.IOException;
import java.util.ArrayList;
import java.util.List;
import java.util.Optional;

/**
 * 验网关签名，再按网关传来的用户编号装配当前用户。
 * 业务服务不直接对外暴露；即使被直连，没有正确签名也只会得到 401。
 */
@Slf4j
public class GatewayAuthFilter extends OncePerRequestFilter {

    private final SecurityProperties properties;
    private final LoginUserLoader loginUserLoader;
    private final SecurityResponseWriter responseWriter;

    public GatewayAuthFilter(SecurityProperties properties, LoginUserLoader loginUserLoader,
                             SecurityResponseWriter responseWriter) {
        this.properties = properties;
        this.loginUserLoader = loginUserLoader;
        this.responseWriter = responseWriter;
    }

    @Override
    protected boolean shouldNotFilter(HttpServletRequest request) {
        return request.getRequestURI().startsWith("/actuator/health");
    }

    @Override
    protected void doFilterInternal(HttpServletRequest request, HttpServletResponse response, FilterChain chain)
            throws ServletException, IOException {
        String userId = request.getHeader(AuthConstants.HEADER_USER_ID);
        String tokenHash = request.getHeader(AuthConstants.HEADER_TOKEN_HASH);
        if (!signatureValid(request, userId, tokenHash)) {
            log.warn("拒绝未经网关签名的请求：{} {}", request.getMethod(), request.getRequestURI());
            responseWriter.write(response, ErrorCode.UNAUTHORIZED, "请求必须经过网关");
            return;
        }
        if (StringUtils.hasText(userId)) {
            Optional<LoginUser> user = loginUserLoader.load(Long.valueOf(userId), tokenHash);
            if (user.isEmpty()) {
                responseWriter.write(response, ErrorCode.UNAUTHORIZED, "账号不存在或已停用");
                return;
            }
            SecurityContext context = SecurityContextHolder.createEmptyContext();
            context.setAuthentication(UsernamePasswordAuthenticationToken.authenticated(
                    user.get(), null, authorities(user.get())));
            SecurityContextHolder.setContext(context);
        }
        try {
            chain.doFilter(request, response);
        } finally {
            SecurityContextHolder.clearContext();
        }
    }

    private boolean signatureValid(HttpServletRequest request, String userId, String tokenHash) {
        String ts = request.getHeader(AuthConstants.HEADER_GATEWAY_TS);
        String sign = request.getHeader(AuthConstants.HEADER_GATEWAY_SIGN);
        if (!StringUtils.hasText(ts) || !StringUtils.hasText(sign)) {
            return false;
        }
        long timestamp;
        try {
            timestamp = Long.parseLong(ts);
        } catch (NumberFormatException e) {
            return false;
        }
        if (Math.abs(System.currentTimeMillis() - timestamp) > properties.getSignMaxSkew().toMillis()) {
            return false;
        }
        return GatewaySigner.verify(properties.getGatewaySignSecret(), userId, tokenHash, timestamp, sign);
    }

    private static List<GrantedAuthority> authorities(LoginUser user) {
        List<GrantedAuthority> authorities = new ArrayList<>();
        user.roles().forEach(role -> authorities.add(new SimpleGrantedAuthority("ROLE_" + role)));
        user.permissions().forEach(perm -> authorities.add(new SimpleGrantedAuthority(perm)));
        return authorities;
    }
}
