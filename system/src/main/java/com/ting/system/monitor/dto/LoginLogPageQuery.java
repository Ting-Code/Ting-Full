package com.ting.system.monitor.dto;

import com.ting.common.core.page.PageQuery;
import lombok.Data;
import lombok.EqualsAndHashCode;
import org.springframework.format.annotation.DateTimeFormat;

import java.time.LocalDate;

@Data
@EqualsAndHashCode(callSuper = true)
public class LoginLogPageQuery extends PageQuery {

    /** 用户名或邮箱，模糊匹配 */
    private String username;
    private String ip;
    private Integer status;
    private String loginType;

    /** 起止日期，含当天 */
    @DateTimeFormat(iso = DateTimeFormat.ISO.DATE)
    private LocalDate beginDate;
    @DateTimeFormat(iso = DateTimeFormat.ISO.DATE)
    private LocalDate endDate;
}
