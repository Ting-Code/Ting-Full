package com.ting.biz.service;

import com.baomidou.mybatisplus.core.conditions.query.LambdaQueryWrapper;
import com.baomidou.mybatisplus.core.conditions.update.LambdaUpdateWrapper;
import com.ting.biz.dto.PaymentResult;
import com.ting.biz.entity.PaymentRecord;
import com.ting.biz.entity.RideOrder;
import com.ting.biz.mapper.PaymentRecordMapper;
import com.ting.biz.mapper.RideOrderMapper;
import com.ting.biz.order.OrderStatus;
import com.ting.common.exception.BizException;
import lombok.RequiredArgsConstructor;
import org.springframework.data.redis.core.StringRedisTemplate;
import org.springframework.stereotype.Service;
import org.springframework.transaction.annotation.Transactional;
import org.springframework.util.StringUtils;

import java.time.Duration;

/**
 * 账单与支付：【关键】幂等键防重复支付；渠道 SDK/分账仅笔记概念。
 */
@Service
@RequiredArgsConstructor
public class PaymentService {

    private static final Duration IDEM_TTL = Duration.ofHours(24);
    private static final String IDEM_KEY = "pay:idem:";
    private static final int PAY_OK = 1;

    private final RideOrderMapper rideOrderMapper;
    private final PaymentRecordMapper paymentRecordMapper;
    private final StringRedisTemplate stringRedisTemplate;

    /** 司机发送账单：FINISHED → WAITING_PAY */
    @Transactional(rollbackFor = Exception.class)
    public RideOrder sendBill(Long driverId, Long orderId) {
        if (driverId == null || driverId < 1) {
            throw new BizException(401, "未登录");
        }
        RideOrder order = rideOrderMapper.selectById(orderId);
        if (order == null) {
            throw new BizException("订单不存在");
        }
        if (!driverId.equals(order.getDriverId())) {
            throw new BizException(403, "非本单司机");
        }
        int rows = rideOrderMapper.update(null, new LambdaUpdateWrapper<RideOrder>()
                .eq(RideOrder::getId, orderId)
                .eq(RideOrder::getDriverId, driverId)
                .eq(RideOrder::getStatus, OrderStatus.FINISHED.getCode())
                .set(RideOrder::getStatus, OrderStatus.WAITING_PAY.getCode()));
        if (rows != 1) {
            throw new BizException("仅「行程结束」可发送账单");
        }
        return rideOrderMapper.selectById(orderId);
    }

    /**
     * 乘客支付：须带幂等键。同一 key 重试返回同一结果，不重复记账。
     * 本桩直接标记已支付（不接微信/支付宝 SDK）。
     */
    @Transactional(rollbackFor = Exception.class)
    public PaymentResult pay(Long passengerId, Long orderId, String idempotentKey) {
        if (passengerId == null || passengerId < 1) {
            throw new BizException(401, "未登录");
        }
        if (!StringUtils.hasText(idempotentKey) || idempotentKey.length() > 64) {
            throw new BizException("缺少或非法幂等键 Idempotency-Key");
        }
        idempotentKey = idempotentKey.trim();

        // 已有流水（DB 唯一键）→ 重放
        PaymentRecord existed = paymentRecordMapper.selectOne(new LambdaQueryWrapper<PaymentRecord>()
                .eq(PaymentRecord::getIdempotentKey, idempotentKey));
        if (existed != null) {
            return toResult(existed, true);
        }

        Boolean first = stringRedisTemplate.opsForValue()
                .setIfAbsent(IDEM_KEY + idempotentKey, String.valueOf(orderId), IDEM_TTL);
        if (Boolean.FALSE.equals(first)) {
            // 并发占坑中或已写库：再查一次
            PaymentRecord again = paymentRecordMapper.selectOne(new LambdaQueryWrapper<PaymentRecord>()
                    .eq(PaymentRecord::getIdempotentKey, idempotentKey));
            if (again != null) {
                return toResult(again, true);
            }
            throw new BizException("支付处理中，请勿重复提交");
        }

        try {
            RideOrder order = rideOrderMapper.selectById(orderId);
            if (order == null) {
                throw new BizException("订单不存在");
            }
            if (!passengerId.equals(order.getPassengerId())) {
                throw new BizException(403, "非本单乘客");
            }
            if (!Integer.valueOf(OrderStatus.WAITING_PAY.getCode()).equals(order.getStatus())) {
                throw new BizException("订单不是待支付状态");
            }

            PaymentRecord record = new PaymentRecord();
            record.setOrderId(orderId);
            record.setPassengerId(passengerId);
            record.setAmount(order.getAmount());
            record.setStatus(PAY_OK);
            record.setIdempotentKey(idempotentKey);
            try {
                paymentRecordMapper.insert(record);
            } catch (Exception e) {
                // 唯一键冲突：并发另一请求已插入
                PaymentRecord dup = paymentRecordMapper.selectOne(new LambdaQueryWrapper<PaymentRecord>()
                        .eq(PaymentRecord::getIdempotentKey, idempotentKey));
                if (dup != null) {
                    return toResult(dup, true);
                }
                throw e;
            }

            int rows = rideOrderMapper.update(null, new LambdaUpdateWrapper<RideOrder>()
                    .eq(RideOrder::getId, orderId)
                    .eq(RideOrder::getPassengerId, passengerId)
                    .eq(RideOrder::getStatus, OrderStatus.WAITING_PAY.getCode())
                    .set(RideOrder::getStatus, OrderStatus.PAID.getCode()));
            if (rows != 1) {
                throw new BizException("支付失败：订单状态已变");
            }

            return toResult(record, false);
        } catch (RuntimeException e) {
            stringRedisTemplate.delete(IDEM_KEY + idempotentKey);
            throw e;
        }
    }

    private PaymentResult toResult(PaymentRecord record, boolean replay) {
        RideOrder order = rideOrderMapper.selectById(record.getOrderId());
        PaymentResult r = new PaymentResult();
        r.setOrderId(record.getOrderId());
        r.setPaymentId(record.getId());
        r.setAmount(record.getAmount());
        r.setOrderStatus(order == null ? null : order.getStatus());
        r.setReplay(replay);
        return r;
    }
}
