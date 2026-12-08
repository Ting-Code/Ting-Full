package com.ting.biz.controller;

import com.ting.biz.dto.PaymentResult;
import com.ting.biz.entity.RideOrder;
import com.ting.biz.service.PaymentService;
import com.ting.common.constant.AuthConstants;
import com.ting.common.exception.BizException;
import com.ting.common.result.R;
import lombok.RequiredArgsConstructor;
import org.springframework.web.bind.annotation.PathVariable;
import org.springframework.web.bind.annotation.PostMapping;
import org.springframework.web.bind.annotation.RequestHeader;
import org.springframework.web.bind.annotation.RequestMapping;
import org.springframework.web.bind.annotation.RestController;

@RestController
@RequestMapping("/biz/orders")
@RequiredArgsConstructor
public class PaymentController {

    private final PaymentService paymentService;

    /** 司机发送账单 FINISHED→WAITING_PAY（课内再推消息；本仓先改状态） */
    @PostMapping("/{id}/send-bill")
    public R<RideOrder> sendBill(
            @PathVariable Long id,
            @RequestHeader(value = AuthConstants.USER_ID_HEADER, required = false) Long userId) {
        requireLogin(userId);
        return R.ok(paymentService.sendBill(userId, id));
    }

    /**
     * 乘客支付。必须带 Idempotency-Key（客户端生成，重试沿用同一值）。
     */
    @PostMapping("/{id}/pay")
    public R<PaymentResult> pay(
            @PathVariable Long id,
            @RequestHeader(value = AuthConstants.USER_ID_HEADER, required = false) Long userId,
            @RequestHeader(value = "Idempotency-Key", required = false) String idempotentKey) {
        requireLogin(userId);
        return R.ok(paymentService.pay(userId, id, idempotentKey));
    }

    private static void requireLogin(Long userId) {
        if (userId == null) {
            throw new BizException(401, "未登录");
        }
    }
}
