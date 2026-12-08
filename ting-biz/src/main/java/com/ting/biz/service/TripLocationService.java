package com.ting.biz.service;

import com.ting.biz.dto.LatLngView;
import com.ting.biz.dto.ShareView;
import com.ting.biz.entity.RideOrder;
import com.ting.biz.mapper.RideOrderMapper;
import com.ting.biz.order.OrderStatus;
import com.ting.common.exception.BizException;
import lombok.RequiredArgsConstructor;
import org.springframework.data.redis.core.StringRedisTemplate;
import org.springframework.stereotype.Service;
import org.springframework.util.StringUtils;

import java.time.Duration;

/**
 * 履约期定位缓存（普通 String，非 GEO）。
 * 与接单 GEO 分离：同显只需按订单取司机实时点。
 */
@Service
@RequiredArgsConstructor
public class TripLocationService {

    private static final String LOC_KEY = "order:location:";
    private static final Duration LOC_TTL = Duration.ofMinutes(10);

    private final StringRedisTemplate stringRedisTemplate;
    private final RideOrderMapper rideOrderMapper;

    /** 司机上报履约定位 */
    public void upload(Long driverId, Long orderId, double lat, double lng) {
        RideOrder order = requireDriverOrder(driverId, orderId);
        assertActiveTrip(order);
        stringRedisTemplate.opsForValue().set(
                LOC_KEY + orderId,
                lat + "#" + lng,
                LOC_TTL);
    }

    public LatLngView getDriverLive(Long requesterId, Long orderId) {
        requireOwned(requesterId, orderId);
        return readLive(orderId);
    }

    /**
     * 同显判断：按状态决定规划哪一段；赶往上车点时附带司机实时点（若有）。
     */
    public ShareView shareView(Long requesterId, Long orderId) {
        RideOrder order = requireOwned(requesterId, orderId);
        ShareView view = new ShareView();
        view.setOrderId(order.getId());
        view.setStatus(order.getStatus());
        view.setFrom(new LatLngView(order.getFromLat().doubleValue(), order.getFromLng().doubleValue()));
        view.setTo(new LatLngView(order.getToLat().doubleValue(), order.getToLng().doubleValue()));

        int st = order.getStatus() == null ? -1 : order.getStatus();
        if (st == OrderStatus.ACCEPTED.getCode()) {
            // 赶往上车点：需要司机实时定位 → 上车点
            view.setRouteMode("TO_PICKUP");
            view.setRouteStartHint("DRIVER_LIVE");
            view.setRouteEndHint("ORDER_FROM");
            view.setNeedDriverLiveLocation(true);
            view.setDriverLive(readLive(orderId));
        } else if (st == OrderStatus.ARRIVED.getCode()
                || st == OrderStatus.IN_PROGRESS.getCode()) {
            // 已到/行程中：乘客侧常用「当前定位 → 终点」；后端给出订单终点
            view.setRouteMode("TO_DEST");
            view.setRouteStartHint("CLIENT_LIVE");
            view.setRouteEndHint("ORDER_TO");
            view.setNeedDriverLiveLocation(false);
            // 仍可读司机点，供司机端自用
            view.setDriverLive(readLive(orderId));
        } else {
            view.setRouteMode("NONE");
            view.setRouteStartHint("NONE");
            view.setRouteEndHint("NONE");
            view.setNeedDriverLiveLocation(false);
        }
        return view;
    }

    private LatLngView readLive(Long orderId) {
        String raw = stringRedisTemplate.opsForValue().get(LOC_KEY + orderId);
        if (!StringUtils.hasText(raw) || !raw.contains("#")) {
            return null;
        }
        String[] p = raw.split("#", 2);
        return new LatLngView(Double.parseDouble(p[0]), Double.parseDouble(p[1]));
    }

    private void assertActiveTrip(RideOrder order) {
        Integer st = order.getStatus();
        if (st == null) {
            throw new BizException("订单状态无效");
        }
        if (st != OrderStatus.ACCEPTED.getCode()
                && st != OrderStatus.ARRIVED.getCode()
                && st != OrderStatus.IN_PROGRESS.getCode()) {
            throw new BizException("当前状态无需上报履约定位");
        }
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

    private RideOrder requireOwned(Long requesterId, Long orderId) {
        if (requesterId == null || requesterId < 1) {
            throw new BizException(401, "未登录");
        }
        RideOrder order = rideOrderMapper.selectById(orderId);
        if (order == null) {
            throw new BizException("订单不存在");
        }
        if (!requesterId.equals(order.getPassengerId())
                && (order.getDriverId() == null || !requesterId.equals(order.getDriverId()))) {
            throw new BizException(403, "无权查看该订单");
        }
        return order;
    }
}
