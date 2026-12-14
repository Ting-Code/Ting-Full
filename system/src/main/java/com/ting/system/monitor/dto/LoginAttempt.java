package com.ting.system.monitor.dto;

import com.ting.system.auth.dto.LoginClient;

/**
 * 一次登录请求的来源信息，成功失败都记。
 *
 * @param username 用户输入的用户名，邮箱登录时是邮箱
 */
public record LoginAttempt(String username, LoginType type, LoginClient client, String ip, String userAgent) {
}
