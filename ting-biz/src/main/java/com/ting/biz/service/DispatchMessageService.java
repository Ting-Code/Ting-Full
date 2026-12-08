package com.ting.biz.service;

import com.fasterxml.jackson.core.JsonProcessingException;
import com.fasterxml.jackson.databind.ObjectMapper;
import com.ting.biz.dto.GrabNotifyMessage;
import com.ting.biz.dto.NearbyDriver;
import com.ting.biz.entity.RideOrder;
import com.ting.common.exception.BizException;
import lombok.RequiredArgsConstructor;
import org.springframework.data.redis.core.StringRedisTemplate;
import org.springframework.stereotype.Service;

import java.time.Duration;
import java.util.List;

/**
 * 推单消息桩：每司机一条 Redis List 收件箱。
 * 课内用 RabbitMQ（发布订阅/按司机路由）；此处用 List 保证无 Broker 也能跑通「推→拉」。
 */
@Service
@RequiredArgsConstructor
public class DispatchMessageService {

    public static final String INBOX_KEY = "driver:inbox:";
    private static final Duration INBOX_TTL = Duration.ofHours(2);

    private final StringRedisTemplate stringRedisTemplate;
    private final ObjectMapper objectMapper;

    /** 向匹配司机推抢单通知；LPUSH 保证新单在前（高峰从新到旧） */
    public int pushGrab(RideOrder order, List<NearbyDriver> drivers) {
        if (drivers == null || drivers.isEmpty()) {
            return 0;
        }
        GrabNotifyMessage msg = new GrabNotifyMessage();
        msg.setOrderId(order.getId());
        msg.setPassengerId(order.getPassengerId());
        msg.setFromAddress(order.getFromAddress());
        msg.setToAddress(order.getToAddress());
        msg.setDistanceM(order.getDistanceM());
        msg.setAmount(order.getAmount());
        msg.setCreatedAtMs(System.currentTimeMillis());

        String json;
        try {
            json = objectMapper.writeValueAsString(msg);
        } catch (JsonProcessingException e) {
            throw new BizException("推单序列化失败");
        }

        int n = 0;
        for (NearbyDriver d : drivers) {
            String key = INBOX_KEY + d.getDriverId();
            stringRedisTemplate.opsForList().leftPush(key, json);
            stringRedisTemplate.expire(key, INBOX_TTL);
            n++;
        }
        return n;
    }

    /** 司机拉取一条（非阻塞）；空则 null */
    public GrabNotifyMessage poll(Long driverId) {
        if (driverId == null || driverId < 1) {
            throw new BizException(401, "未登录");
        }
        String json = stringRedisTemplate.opsForList().leftPop(INBOX_KEY + driverId);
        if (json == null) {
            return null;
        }
        try {
            return objectMapper.readValue(json, GrabNotifyMessage.class);
        } catch (JsonProcessingException e) {
            throw new BizException("消息解析失败");
        }
    }
}
