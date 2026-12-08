package com.ting.user.dto;

import lombok.Data;

/**
 * 工作台当日统计（对照订单子系统 searchDriverTodayBusiness）。
 * 本仓库暂无订单表，默认全 0；有订单域后可 Feign/同库替换实现。
 */
@Data
public class TodayBusiness {
    /** 当日有效单量 */
    private int orders = 0;
    /** 当日收入（字符串防精度问题亦可；此处用字符串与课内对齐） */
    private String income = "0";
    /** 当日代驾总时长（小时） */
    private String duration = "0";
}
