package com.ting.system.auth.dto;

public record DeviceCodeResponse(
        String deviceCode,
        String userCode,
        String verificationUri,
        long expiresIn,
        int interval) {
}
