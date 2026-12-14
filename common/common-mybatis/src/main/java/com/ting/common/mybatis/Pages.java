package com.ting.common.mybatis;

import com.baomidou.mybatisplus.core.metadata.IPage;
import com.baomidou.mybatisplus.extension.plugins.pagination.Page;
import com.ting.common.core.page.PageQuery;
import com.ting.common.core.page.PageResult;

import java.util.List;
import java.util.function.Function;

/**
 * 统一分页参数与 MyBatis-Plus 分页对象之间的转换。
 */
public final class Pages {

    private Pages() {
    }

    public static <T> Page<T> of(PageQuery query) {
        return Page.of(query.getPageNum(), query.getPageSize());
    }

    public static <T, R> PageResult<R> toResult(IPage<T> page, Function<List<T>, List<R>> converter) {
        return new PageResult<>(converter.apply(page.getRecords()), page.getTotal(), page.getCurrent(), page.getSize());
    }
}
