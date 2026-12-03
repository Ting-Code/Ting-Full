package com.ting.user.dto;

import lombok.Data;

/**
 * 个人页汇总（对照课内 driver.summary JSON）。
 */
@Data
public class UserSummary {
    /** 等级 */
    private int level = 1;
    /** 累计接单/完成单 */
    private int totalOrder = 0;
    /** 本周单量 */
    private int weekOrder = 0;
    /** 本周好评数 */
    private int weekComment = 0;
    /** 申诉数 */
    private int appeal = 0;
}
