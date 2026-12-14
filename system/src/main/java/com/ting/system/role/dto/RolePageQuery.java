package com.ting.system.role.dto;

import com.ting.common.core.page.PageQuery;
import lombok.Data;
import lombok.EqualsAndHashCode;

@Data
@EqualsAndHashCode(callSuper = true)
public class RolePageQuery extends PageQuery {

    /** 名称或编码，模糊匹配 */
    private String keyword;
    private Integer status;
}
