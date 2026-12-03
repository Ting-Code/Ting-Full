package com.ting.user.dto;

import lombok.AllArgsConstructor;
import lombok.Data;

import java.util.List;

@Data
@AllArgsConstructor
public class LoginResponse {

    private String token;
    private Long userId;
    private String username;
    private String nickname;
    private List<String> roles;
    /**
     * 实名状态：null 未提交；1待审 2通过 3驳回（对照课内 realAuth）。
     */
    private Integer authStatus;
    /** 是否已人脸建档（对照 archive / achieve） */
    private boolean faceEnrolled;
}
