package com.ting.common.core.auth;

import java.util.Set;

/**
 * 用户能看到哪些数据：多个角色的数据范围取并集后的结果。
 *
 * @param all     全部数据，其余字段不再看
 * @param deptIds 能看的部门，已展开下级
 * @param self    能看自己创建或本人的数据
 */
public record DataScope(boolean all, Set<Long> deptIds, boolean self) {

    public static final DataScope ALL = new DataScope(true, Set.of(), false);
    public static final DataScope SELF = new DataScope(false, Set.of(), true);

    public DataScope {
        deptIds = deptIds == null ? Set.of() : Set.copyOf(deptIds);
    }

    /**
     * 一行数据是否可见。
     *
     * @param deptId  数据所属部门
     * @param ownerId 数据所属用户
     * @param userId  当前用户
     */
    public boolean allows(Long deptId, Long ownerId, Long userId) {
        return all
                || (deptId != null && deptIds.contains(deptId))
                || (self && ownerId != null && ownerId.equals(userId));
    }

    public boolean allowsDept(Long deptId) {
        return all || (deptId != null && deptIds.contains(deptId));
    }
}
