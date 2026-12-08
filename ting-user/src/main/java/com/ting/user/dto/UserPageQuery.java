package com.ting.user.dto;

import jakarta.validation.constraints.Max;
import jakarta.validation.constraints.Min;
import lombok.Data;

/**
 * 管理端用户分页查询（对照司机分页：动态条件 + page/size）。
 */
@Data
public class UserPageQuery {

    /** 页码，从 1 起（课内常叫 page，再换算 start） */
    @Min(1)
    private long page = 1;

    @Min(1)
    @Max(100)
    private long size = 10;

    private String nickname;
    private String username;
    /** 账号状态：1启用 0禁用 */
    private Integer status;
    /** 实名状态：1待审 2通过 3驳回；不传则不过滤 */
    private Integer authStatus;
}
