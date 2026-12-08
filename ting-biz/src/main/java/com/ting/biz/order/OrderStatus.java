package com.ting.biz.order;

/**
 * 代驾订单状态（数值对照课内：1待接…5结束…6待支付…）。
 */
public enum OrderStatus {
    WAITING_ACCEPT(1),
    ACCEPTED(2),
    ARRIVED(3),
    IN_PROGRESS(4),
    /** 行程结束，待出账 */
    FINISHED(5),
    /** 账单已发送，待支付 */
    WAITING_PAY(6),
    /** 已支付 */
    PAID(7),
    CANCELLED(9);

    private final int code;

    OrderStatus(int code) {
        this.code = code;
    }

    public int getCode() {
        return code;
    }
}
