package com.ting.system.auth.dto;

import com.fasterxml.jackson.annotation.JsonInclude;

/**
 * 网页登录 token 为空：Token 只在 HttpOnly Cookie 里，页面脚本拿不到，XSS 偷不走。
 */
@JsonInclude(JsonInclude.Include.NON_NULL)
public record LoginResponse(String token, long expiresInSeconds) {
}
