package com.ting.user.dto;

import lombok.Data;

import java.time.LocalDateTime;

@Data
public class UserPageItem {
    private Long id;
    private String username;
    private String nickname;
    private Integer status;
    private Integer authStatus;
    private boolean faceEnrolled;
    private String realName;
    private String tel;
    private LocalDateTime createdAt;
}
