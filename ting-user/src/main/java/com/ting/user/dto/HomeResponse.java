package com.ting.user.dto;

import lombok.Data;

import java.util.Map;

/**
 * 工作台首页聚合：settings + 当日业务（对照 BFF 合并两个 Feign 结果）。
 */
@Data
public class HomeResponse {
    private Map<String, Object> settings;
    private TodayBusiness business;
    private Integer authStatus;
    private boolean faceEnrolled;
}
