package com.ting.system.auth.dto;

public record ProfileResponse(
        Long id,
        String username,
        String nickname,
        String email,
        String phone,
        String avatar,
        Long deptId,
        boolean passwordExpired) {
}
