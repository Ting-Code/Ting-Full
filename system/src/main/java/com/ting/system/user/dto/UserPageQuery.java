package com.ting.system.user.dto;

import com.ting.common.core.page.PageQuery;
import lombok.Data;
import lombok.EqualsAndHashCode;

@Data
@EqualsAndHashCode(callSuper = true)
public class UserPageQuery extends PageQuery {

    /** 用户名、显示名、邮箱，模糊匹配 */
    private String keyword;
    private Integer status;
    /** 选中部门时包含其全部下级 */
    private Long deptId;
}
