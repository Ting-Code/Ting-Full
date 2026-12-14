package com.ting.common.core.page;

import jakarta.validation.constraints.Max;
import jakarta.validation.constraints.Min;
import lombok.Data;

/**
 * 分页参数。每页上限 100，防止一次拉全表。
 */
@Data
public class PageQuery {

    @Min(value = 1, message = "页码从 1 开始")
    private long pageNum = 1;

    @Min(value = 1, message = "每页至少 1 条")
    @Max(value = 100, message = "每页最多 100 条")
    private long pageSize = 10;
}
