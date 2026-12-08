package com.ting.biz.service;

import com.ting.biz.dto.DriverOnlineRequest;
import com.ting.biz.dto.NearbyDriver;
import com.ting.common.exception.BizException;
import lombok.RequiredArgsConstructor;
import org.springframework.data.geo.Circle;
import org.springframework.data.geo.Distance;
import org.springframework.data.geo.GeoResult;
import org.springframework.data.geo.GeoResults;
import org.springframework.data.geo.Metrics;
import org.springframework.data.geo.Point;
import org.springframework.data.redis.connection.RedisGeoCommands;
import org.springframework.data.redis.core.StringRedisTemplate;
import org.springframework.stereotype.Service;
import org.springframework.util.StringUtils;

import java.util.ArrayList;
import java.util.List;

/**
 * 司机定位：Redis GEO + 上线条件缓存。匹配时先半径再按条件过滤。
 */
@Service
@RequiredArgsConstructor
public class DriverLocationService {

    public static final String GEO_KEY = "driver:geo";
    public static final String ONLINE_KEY = "driver:online:";
    /** 默认搜半径（公里） */
    public static final double SEARCH_RADIUS_KM = 5.0;
    /** 定向点距终点小于该值视为顺路（公里） */
    public static final double ORIENT_OK_KM = 3.0;

    private final StringRedisTemplate stringRedisTemplate;

    /** 上线/心跳：写 GEO 点 + 接单条件 */
    public void online(Long driverId, DriverOnlineRequest req) {
        requireDriver(driverId);
        if (req.getAcceptKm() < 1 || req.getMaxOrderKm() < 1) {
            throw new BizException("接单范围/里程须 >= 1");
        }
        // GEO：member=driverId，Point(经度, 纬度) — 顺序勿反
        stringRedisTemplate.opsForGeo().add(
                GEO_KEY,
                new Point(req.getLng(), req.getLat()),
                String.valueOf(driverId));

        String orient = "";
        if (req.getOrientLat() != null && req.getOrientLng() != null) {
            orient = req.getOrientLat() + "," + req.getOrientLng();
        }
        // value: acceptKm|maxOrderKm|orientLat,orientLng(可空)
        String value = req.getAcceptKm() + "|" + req.getMaxOrderKm() + "|" + orient;
        stringRedisTemplate.opsForValue().set(ONLINE_KEY + driverId, value);
    }

    /** 停止接单：删两种缓存 */
    public void offline(Long driverId) {
        requireDriver(driverId);
        stringRedisTemplate.opsForGeo().remove(GEO_KEY, String.valueOf(driverId));
        stringRedisTemplate.delete(ONLINE_KEY + driverId);
    }

    /**
     * 附近合适司机：GEO 半径 → 距离≤接单范围 → 订单里程≤司机上限 → 定向顺路（有则校验）。
     */
    public List<NearbyDriver> findNearby(double fromLat, double fromLng,
                                         double toLat, double toLng,
                                         long orderDistanceM) {
        Point center = new Point(fromLng, fromLat);
        Circle circle = new Circle(center, new Distance(SEARCH_RADIUS_KM, Metrics.KILOMETERS));
        RedisGeoCommands.GeoRadiusCommandArgs args = RedisGeoCommands.GeoRadiusCommandArgs
                .newGeoRadiusArgs().includeDistance().sortAscending();

        GeoResults<RedisGeoCommands.GeoLocation<String>> results =
                stringRedisTemplate.opsForGeo().radius(GEO_KEY, circle, args);

        List<NearbyDriver> matched = new ArrayList<>();
        if (results == null) {
            return matched;
        }
        double orderKm = orderDistanceM / 1000.0;
        for (GeoResult<RedisGeoCommands.GeoLocation<String>> gr : results) {
            String member = gr.getContent().getName();
            double distKm = gr.getDistance().getValue();
            Long driverId;
            try {
                driverId = Long.valueOf(member);
            } catch (NumberFormatException e) {
                continue;
            }
            String online = stringRedisTemplate.opsForValue().get(ONLINE_KEY + driverId);
            if (!StringUtils.hasText(online)) {
                continue;
            }
            String[] parts = online.split("\\|", -1);
            if (parts.length < 2) {
                continue;
            }
            int acceptKm = Integer.parseInt(parts[0]);
            int maxOrderKm = Integer.parseInt(parts[1]);
            if (distKm > acceptKm) {
                continue;
            }
            if (orderKm > maxOrderKm) {
                continue;
            }
            // 定向接单：终点距定向点 ≤ 3km
            if (parts.length >= 3 && StringUtils.hasText(parts[2]) && parts[2].contains(",")) {
                String[] ol = parts[2].split(",");
                double oLat = Double.parseDouble(ol[0]);
                double oLng = Double.parseDouble(ol[1]);
                if (haversineKm(toLat, toLng, oLat, oLng) > ORIENT_OK_KM) {
                    continue;
                }
            }
            matched.add(new NearbyDriver(driverId, distKm));
        }
        return matched;
    }

    private static void requireDriver(Long driverId) {
        if (driverId == null || driverId < 1) {
            throw new BizException(401, "未登录");
        }
    }

    /** 粗略球面距离（公里） */
    static double haversineKm(double lat1, double lng1, double lat2, double lng2) {
        double r = 6371.0;
        double dLat = Math.toRadians(lat2 - lat1);
        double dLng = Math.toRadians(lng2 - lng1);
        double a = Math.sin(dLat / 2) * Math.sin(dLat / 2)
                + Math.cos(Math.toRadians(lat1)) * Math.cos(Math.toRadians(lat2))
                * Math.sin(dLng / 2) * Math.sin(dLng / 2);
        return 2 * r * Math.asin(Math.sqrt(a));
    }
}
