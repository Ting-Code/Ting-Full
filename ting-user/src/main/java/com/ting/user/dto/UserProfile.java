package com.ting.user.dto;

import lombok.Data;

import java.math.BigDecimal;
import java.util.List;

@Data
public class UserProfile {

    private Long id;
    private String username;
    private String nickname;
    private Integer status;
    private List<String> roles;
    /** 实名：null 未提交；1待审 2通过 3驳回 */
    private Integer authStatus;
    private boolean faceEnrolled;
    /** 钱包余额（字符串友好也可，这里用 BigDecimal） */
    private BigDecimal balance;
    private UserSummary summary;
}
