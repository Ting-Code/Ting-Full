package com.ting.system.auth.dto;

/**
 * @param image data URL，前端直接放进 img 的 src
 */
public record CaptchaResponse(String captchaId, String image) {
}
