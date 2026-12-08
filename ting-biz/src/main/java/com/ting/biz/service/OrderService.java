package com.ting.biz.service;

import com.baomidou.mybatisplus.core.conditions.query.LambdaQueryWrapper;
import com.baomidou.mybatisplus.core.conditions.update.LambdaUpdateWrapper;
import com.ting.biz.dto.NearbyDriver;
import com.ting.biz.dto.OrderCreateRequest;
import com.ting.biz.dto.OrderCreateResult;
import com.ting.biz.dto.OrderPreviewRequest;
import com.ting.biz.dto.OrderQuote;
import com.ting.biz.dto.OrderStatusView;
import com.ting.biz.entity.RideOrder;
import com.ting.biz.mapper.RideOrderMapper;
import com.ting.biz.order.OrderStatus;
import com.ting.biz.pricing.PricingService;
import com.ting.common.exception.BizException;
import com.ting.common.map.LatLng;
import com.ting.common.map.MapService;
import com.ting.common.map.RouteEstimate;
import lombok.RequiredArgsConstructor;
import org.springframework.data.redis.core.StringRedisTemplate;
import org.springframework.stereotype.Service;
import org.springframework.transaction.annotation.Transactional;
import org.springframework.util.StringUtils;

import java.math.BigDecimal;
import java.time.Duration;
import java.time.LocalDateTime;
import java.util.List;
import java.util.stream.Collectors;

@Service
@RequiredArgsConstructor
public class OrderService {

    private static final Duration ORDER_TTL = Duration.ofMinutes(15);
    private static final Duration GRAB_TTL = Duration.ofMinutes(16);
    private static final Duration ARRIVE_FLAG_TTL = Duration.ofHours(6);
    private static final String ACTIVE_KEY = "order:active:";
    private static final String GRAB_OPEN_KEY = "order:grab:";
    private static final String GRAB_OWNER_KEY = "order:owner:";
    /** 1=司机已点到达；2=乘客已确认到达（开始代驾前握手） */
    private static final String ARRIVE_FLAG_KEY = "order:arrive:";

    private final MapService mapService;
    private final PricingService pricingService;
    private final RideOrderMapper rideOrderMapper;
    private final StringRedisTemplate stringRedisTemplate;
    private final DriverLocationService driverLocationService;
    private final DispatchMessageService dispatchMessageService;

    public OrderQuote preview(OrderPreviewRequest req) {
        return buildQuote(req.getFromLat(), req.getFromLng(), req.getToLat(), req.getToLng());
    }

    @Transactional(rollbackFor = Exception.class)
    public OrderCreateResult create(Long passengerId, OrderCreateRequest req) {
        if (passengerId == null || passengerId < 1) {
            throw new BizException(401, "未登录");
        }

        Long open = rideOrderMapper.selectCount(new LambdaQueryWrapper<RideOrder>()
                .eq(RideOrder::getPassengerId, passengerId)
                .in(RideOrder::getStatus, List.of(
                        OrderStatus.WAITING_ACCEPT.getCode(),
                        OrderStatus.ACCEPTED.getCode(),
                        OrderStatus.ARRIVED.getCode(),
                        OrderStatus.IN_PROGRESS.getCode())));
        if (open != null && open > 0) {
            throw new BizException("已有进行中的订单，请勿重复下单");
        }

        Boolean locked = stringRedisTemplate.opsForValue()
                .setIfAbsent(ACTIVE_KEY + passengerId, "1", ORDER_TTL);
        if (Boolean.FALSE.equals(locked)) {
            throw new BizException("下单处理中，请勿重复提交");
        }

        try {
            OrderQuote quote = buildQuote(req.getFromLat(), req.getFromLng(), req.getToLat(), req.getToLng());

            List<NearbyDriver> nearby = driverLocationService.findNearby(
                    req.getFromLat(), req.getFromLng(),
                    req.getToLat(), req.getToLng(),
                    quote.getDistanceMeters());
            if (nearby.isEmpty()) {
                throw new BizException("附近暂无合适司机，请稍后再试");
            }

            RideOrder order = new RideOrder();
            order.setPassengerId(passengerId);
            order.setStatus(OrderStatus.WAITING_ACCEPT.getCode());
            order.setFromAddress(req.getFromAddress().trim());
            order.setToAddress(req.getToAddress().trim());
            order.setFromLat(BigDecimal.valueOf(req.getFromLat()));
            order.setFromLng(BigDecimal.valueOf(req.getFromLng()));
            order.setToLat(BigDecimal.valueOf(req.getToLat()));
            order.setToLng(BigDecimal.valueOf(req.getToLng()));
            order.setDistanceM(quote.getDistanceMeters());
            order.setDurationS(quote.getDurationSeconds());
            order.setAmount(quote.getAmount());
            order.setPlateNo(trimToNull(req.getPlateNo()));
            order.setCarType(trimToNull(req.getCarType()));
            order.setRemark(trimToNull(req.getRemark()));
            order.setExpireAt(LocalDateTime.now().plus(ORDER_TTL));
            rideOrderMapper.insert(order);

            stringRedisTemplate.opsForValue().set(GRAB_OPEN_KEY + order.getId(), "OPEN", GRAB_TTL);

            int pushed = dispatchMessageService.pushGrab(order, nearby);

            OrderCreateResult result = new OrderCreateResult();
            result.setOrder(order);
            result.setMatchedDriverIds(nearby.stream()
                    .map(NearbyDriver::getDriverId)
                    .collect(Collectors.toList()));
            result.setPushed(pushed);
            return result;
        } catch (RuntimeException e) {
            stringRedisTemplate.delete(ACTIVE_KEY + passengerId);
            throw e;
        }
    }

    @Transactional(rollbackFor = Exception.class)
    public RideOrder grab(Long driverId, Long orderId) {
        if (driverId == null || driverId < 1) {
            throw new BizException(401, "未登录");
        }
        if (orderId == null || orderId < 1) {
            throw new BizException("订单无效");
        }

        String openKey = GRAB_OPEN_KEY + orderId;
        String ownerKey = GRAB_OWNER_KEY + orderId;

        if (Boolean.FALSE.equals(stringRedisTemplate.hasKey(openKey))) {
            throw new BizException("抢单失败：订单不可抢或已过期");
        }

        Boolean won = stringRedisTemplate.opsForValue()
                .setIfAbsent(ownerKey, String.valueOf(driverId), ORDER_TTL);
        if (!Boolean.TRUE.equals(won)) {
            throw new BizException("抢单失败：手慢了");
        }

        try {
            int rows = rideOrderMapper.update(null, new LambdaUpdateWrapper<RideOrder>()
                    .eq(RideOrder::getId, orderId)
                    .eq(RideOrder::getStatus, OrderStatus.WAITING_ACCEPT.getCode())
                    .isNull(RideOrder::getDriverId)
                    .set(RideOrder::getDriverId, driverId)
                    .set(RideOrder::getStatus, OrderStatus.ACCEPTED.getCode()));
            if (rows != 1) {
                throw new BizException("抢单失败：订单状态已变");
            }
            stringRedisTemplate.delete(openKey);
            return requireOwned(orderId, driverId);
        } catch (RuntimeException e) {
            stringRedisTemplate.delete(ownerKey);
            throw e;
        }
    }

    public OrderStatusView status(Long orderId, Long requesterId) {
        RideOrder order = requireOwned(orderId, requesterId);
        OrderStatusView view = new OrderStatusView();
        view.setOrderId(order.getId());
        view.setStatus(order.getStatus());
        view.setDriverId(order.getDriverId());
        view.setPassengerId(order.getPassengerId());
        return view;
    }

    @Transactional(rollbackFor = Exception.class)
    public void cancelWaiting(Long passengerId, Long orderId) {
        if (passengerId == null || passengerId < 1) {
            throw new BizException(401, "未登录");
        }
        RideOrder order = rideOrderMapper.selectById(orderId);
        if (order == null) {
            throw new BizException("订单不存在");
        }
        if (!passengerId.equals(order.getPassengerId())) {
            throw new BizException(403, "无权关闭该订单");
        }
        if (!Integer.valueOf(OrderStatus.WAITING_ACCEPT.getCode()).equals(order.getStatus())) {
            throw new BizException("仅待接单订单可关闭");
        }

        clearGrabKeys(orderId);
        int rows = rideOrderMapper.update(null, new LambdaUpdateWrapper<RideOrder>()
                .eq(RideOrder::getId, orderId)
                .eq(RideOrder::getPassengerId, passengerId)
                .eq(RideOrder::getStatus, OrderStatus.WAITING_ACCEPT.getCode())
                .set(RideOrder::getStatus, OrderStatus.CANCELLED.getCode()));
        if (rows != 1) {
            throw new BizException("关闭失败：订单状态已变");
        }
        stringRedisTemplate.delete(ACTIVE_KEY + passengerId);
    }

    /**
     * 司机到达上车点：ACCEPTED → ARRIVED，并写 Redis 握手标志=1。
     */
    @Transactional(rollbackFor = Exception.class)
    public RideOrder arrive(Long driverId, Long orderId) {
        RideOrder order = requireDriverOrder(driverId, orderId);
        if (!Integer.valueOf(OrderStatus.ACCEPTED.getCode()).equals(order.getStatus())) {
            throw new BizException("仅「已接单」可确认到达");
        }
        int rows = rideOrderMapper.update(null, new LambdaUpdateWrapper<RideOrder>()
                .eq(RideOrder::getId, orderId)
                .eq(RideOrder::getDriverId, driverId)
                .eq(RideOrder::getStatus, OrderStatus.ACCEPTED.getCode())
                .set(RideOrder::getStatus, OrderStatus.ARRIVED.getCode()));
        if (rows != 1) {
            throw new BizException("到达失败：状态已变");
        }
        stringRedisTemplate.opsForValue().set(ARRIVE_FLAG_KEY + orderId, "1", ARRIVE_FLAG_TTL);
        return requireOwned(orderId, driverId);
    }

    /**
     * 乘客确认司机已到：只改 Redis 标志 1→2，不改订单状态（对照课内）。
     */
    public boolean confirmArrive(Long passengerId, Long orderId) {
        RideOrder order = requirePassengerOrder(passengerId, orderId);
        if (!Integer.valueOf(OrderStatus.ARRIVED.getCode()).equals(order.getStatus())) {
            throw new BizException("仅「司机已到达」可确认");
        }
        String key = ARRIVE_FLAG_KEY + orderId;
        String flag = stringRedisTemplate.opsForValue().get(key);
        if (!"1".equals(flag)) {
            throw new BizException("司机尚未确认到达，或已确认过");
        }
        stringRedisTemplate.opsForValue().set(key, "2", ARRIVE_FLAG_TTL);
        return true;
    }

    /**
     * 司机开始代驾：须乘客已确认（标志=2），ARRIVED → IN_PROGRESS。
     */
    @Transactional(rollbackFor = Exception.class)
    public RideOrder start(Long driverId, Long orderId) {
        RideOrder order = requireDriverOrder(driverId, orderId);
        if (!Integer.valueOf(OrderStatus.ARRIVED.getCode()).equals(order.getStatus())) {
            throw new BizException("仅「已到达」可开始代驾");
        }
        String flag = stringRedisTemplate.opsForValue().get(ARRIVE_FLAG_KEY + orderId);
        if (!"2".equals(flag)) {
            throw new BizException("乘客尚未确认到达，无法开始");
        }
        int rows = rideOrderMapper.update(null, new LambdaUpdateWrapper<RideOrder>()
                .eq(RideOrder::getId, orderId)
                .eq(RideOrder::getDriverId, driverId)
                .eq(RideOrder::getStatus, OrderStatus.ARRIVED.getCode())
                .set(RideOrder::getStatus, OrderStatus.IN_PROGRESS.getCode()));
        if (rows != 1) {
            throw new BizException("开始失败：状态已变");
        }
        stringRedisTemplate.delete(ARRIVE_FLAG_KEY + orderId);
        return requireOwned(orderId, driverId);
    }

    /**
     * 司机结束行程：IN_PROGRESS → FINISHED。
     */
    @Transactional(rollbackFor = Exception.class)
    public RideOrder finish(Long driverId, Long orderId) {
        RideOrder order = requireDriverOrder(driverId, orderId);
        if (!Integer.valueOf(OrderStatus.IN_PROGRESS.getCode()).equals(order.getStatus())) {
            throw new BizException("仅「行程中」可结束");
        }
        int rows = rideOrderMapper.update(null, new LambdaUpdateWrapper<RideOrder>()
                .eq(RideOrder::getId, orderId)
                .eq(RideOrder::getDriverId, driverId)
                .eq(RideOrder::getStatus, OrderStatus.IN_PROGRESS.getCode())
                .set(RideOrder::getStatus, OrderStatus.FINISHED.getCode()));
        if (rows != 1) {
            throw new BizException("结束失败：状态已变");
        }
        stringRedisTemplate.delete(ACTIVE_KEY + order.getPassengerId());
        stringRedisTemplate.delete(GRAB_OWNER_KEY + orderId);
        return requireOwned(orderId, driverId);
    }

    /** 当前进行中订单（闪退后重进用；乘客或司机） */
    public RideOrder current(Long userId) {
        if (userId == null || userId < 1) {
            throw new BizException(401, "未登录");
        }
        RideOrder asPassenger = rideOrderMapper.selectOne(new LambdaQueryWrapper<RideOrder>()
                .eq(RideOrder::getPassengerId, userId)
                .in(RideOrder::getStatus, List.of(
                        OrderStatus.WAITING_ACCEPT.getCode(),
                        OrderStatus.ACCEPTED.getCode(),
                        OrderStatus.ARRIVED.getCode(),
                        OrderStatus.IN_PROGRESS.getCode()))
                .orderByDesc(RideOrder::getId)
                .last("LIMIT 1"));
        if (asPassenger != null) {
            return asPassenger;
        }
        return rideOrderMapper.selectOne(new LambdaQueryWrapper<RideOrder>()
                .eq(RideOrder::getDriverId, userId)
                .in(RideOrder::getStatus, List.of(
                        OrderStatus.ACCEPTED.getCode(),
                        OrderStatus.ARRIVED.getCode(),
                        OrderStatus.IN_PROGRESS.getCode()))
                .orderByDesc(RideOrder::getId)
                .last("LIMIT 1"));
    }

    public RideOrder get(Long id, Long requesterId) {
        return requireOwned(id, requesterId);
    }

    private RideOrder requireDriverOrder(Long driverId, Long orderId) {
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
        return order;
    }

    private RideOrder requirePassengerOrder(Long passengerId, Long orderId) {
        if (passengerId == null || passengerId < 1) {
            throw new BizException(401, "未登录");
        }
        RideOrder order = rideOrderMapper.selectById(orderId);
        if (order == null) {
            throw new BizException("订单不存在");
        }
        if (!passengerId.equals(order.getPassengerId())) {
            throw new BizException(403, "非本单乘客");
        }
        return order;
    }

    private RideOrder requireOwned(Long id, Long requesterId) {
        RideOrder order = rideOrderMapper.selectById(id);
        if (order == null) {
            throw new BizException("订单不存在");
        }
        if (requesterId != null && !requesterId.equals(order.getPassengerId())
                && (order.getDriverId() == null || !requesterId.equals(order.getDriverId()))) {
            throw new BizException(403, "无权查看该订单");
        }
        return order;
    }

    private void clearGrabKeys(Long orderId) {
        stringRedisTemplate.delete(GRAB_OPEN_KEY + orderId);
        stringRedisTemplate.delete(GRAB_OWNER_KEY + orderId);
    }

    private OrderQuote buildQuote(double fromLat, double fromLng, double toLat, double toLng) {
        RouteEstimate est = mapService.estimateDriving(new LatLng(fromLat, fromLng), new LatLng(toLat, toLng));
        OrderQuote q = new OrderQuote();
        q.setDistanceMeters(est.getDistanceMeters());
        q.setDurationSeconds(est.getDurationSeconds());
        q.setAmount(pricingService.quote(est.getDistanceMeters(), est.getDurationSeconds()));
        return q;
    }

    private static String trimToNull(String s) {
        return StringUtils.hasText(s) ? s.trim() : null;
    }
}
