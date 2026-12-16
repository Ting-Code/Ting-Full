package com.ting.system.auth.dto;

import jakarta.validation.constraints.NotBlank;

public record CliTokenRequest(
        @NotBlank String code,
        @NotBlank String state,
        @NotBlank String redirectUri) {
}
