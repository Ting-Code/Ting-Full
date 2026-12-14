package com.ting.system.monitor.dto;

import com.ting.common.core.page.PageQuery;
import lombok.Data;
import lombok.EqualsAndHashCode;
import org.springframework.format.annotation.DateTimeFormat;

import java.time.LocalDate;

@Data
@EqualsAndHashCode(callSuper = true)
public class OperLogPageQuery extends PageQuery {

    /** 操作人，模糊匹配 */
    private String username;
    private String module;
    /** 操作名，模糊匹配 */
    private String action;
    private Integer status;

    /** 起止日期，含当天 */
    @DateTimeFormat(iso = DateTimeFormat.ISO.DATE)
    private LocalDate beginDate;
    @DateTimeFormat(iso = DateTimeFormat.ISO.DATE)
    private LocalDate endDate;
}
