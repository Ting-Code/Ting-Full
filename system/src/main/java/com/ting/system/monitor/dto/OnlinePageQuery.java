package com.ting.system.monitor.dto;

import com.ting.common.core.page.PageQuery;
import lombok.Data;
import lombok.EqualsAndHashCode;

@Data
@EqualsAndHashCode(callSuper = true)
public class OnlinePageQuery extends PageQuery {

    /** 用户名模糊匹配 */
    private String username;

    /** IP 前缀匹配 */
    private String ip;
}