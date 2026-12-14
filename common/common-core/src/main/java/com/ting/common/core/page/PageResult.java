package com.ting.common.core.page;

import java.util.List;
import java.util.function.Function;

/**
 * 分页结果。
 */
public record PageResult<T>(List<T> records, long total, long pageNum, long pageSize) {

    public static <T> PageResult<T> empty(PageQuery query) {
        return new PageResult<>(List.of(), 0, query.getPageNum(), query.getPageSize());
    }

    public <R> PageResult<R> map(Function<T, R> mapper) {
        return new PageResult<>(records.stream().map(mapper).toList(), total, pageNum, pageSize);
    }
}
