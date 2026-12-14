package com.ting.common.web;

import com.ting.common.core.auth.AuthConstants;
import jakarta.servlet.http.HttpServletRequest;
import org.springframework.util.StringUtils;

public final class ClientIp {

    private ClientIp() {
    }

    /**
     * 只认网关写的头；X-Forwarded-For 第一段是客户端自己填的，能伪造。
     */
    public static String of(HttpServletRequest request) {
        String ip = request.getHeader(AuthConstants.HEADER_CLIENT_IP);
        return StringUtils.hasText(ip) ? ip : request.getRemoteAddr();
    }
}
