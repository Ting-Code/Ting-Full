package com.ting.common.mybatis;

import com.baomidou.mybatisplus.core.conditions.query.LambdaQueryWrapper;
import com.baomidou.mybatisplus.core.toolkit.support.SFunction;
import com.ting.common.core.auth.DataScope;

/**
 * 把数据范围变成查询条件。在 Service 里显式调用，看代码就知道哪条查询受数据权限约束。
 */
public final class DataScopes {

    private DataScopes() {
    }

    /**
     * 追加 {@code AND (dept_col IN (...) OR owner_col = 当前用户)}；范围为空时追加恒假条件，一行都查不到。
     *
     * @param deptColumn  数据所属部门列
     * @param ownerColumn 数据所属用户列，用户表就是主键
     */
    public static <T> LambdaQueryWrapper<T> apply(LambdaQueryWrapper<T> wrapper, DataScope scope, Long userId,
                                                  SFunction<T, ?> deptColumn, SFunction<T, ?> ownerColumn) {
        if (scope.all()) {
            return wrapper;
        }
        boolean byDept = !scope.deptIds().isEmpty();
        boolean bySelf = scope.self() && userId != null;
        if (!byDept && !bySelf) {
            return wrapper.apply("1 = 0");
        }
        return wrapper.and(w -> {
            if (byDept) {
                w.in(deptColumn, scope.deptIds());
            }
            if (byDept && bySelf) {
                w.or();
            }
            if (bySelf) {
                w.eq(ownerColumn, userId);
            }
        });
    }

    /**
     * 无部门字段的表（如角色）：非「全部」时只看归属人是自己的行。
     */
    public static <T> LambdaQueryWrapper<T> applyOwner(LambdaQueryWrapper<T> wrapper, DataScope scope, Long userId,
                                                       SFunction<T, ?> ownerColumn) {
        if (scope.all()) {
            return wrapper;
        }
        if (userId == null) {
            return wrapper.apply("1 = 0");
        }
        return wrapper.eq(ownerColumn, userId);
    }
}
