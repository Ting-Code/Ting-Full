package com.ting.user.dto;

import jakarta.validation.constraints.NotBlank;
import lombok.Data;

@Data
public class EnrollFaceRequest {

    /** 面部照片 Base64；可带 data:image/...;base64, 前缀 */
    @NotBlank
    private String photoBase64;
}
