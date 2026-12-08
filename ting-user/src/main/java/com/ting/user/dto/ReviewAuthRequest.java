package com.ting.user.dto;

import jakarta.validation.constraints.NotNull;
import lombok.Data;

/**
 * 管理端审批实名（对照更新 realAuth）。
 * APPROVE→2 通过；REJECT→3 驳回；REVOKE→1 待审（撤销通过，需重审）。
 */
@Data
public class ReviewAuthRequest {

    @NotNull
    private Long userId;

    /**
     * APPROVE / REJECT / REVOKE
     */
    @NotNull
    private String action;
}
