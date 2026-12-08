package com.ting.user.service;

import com.baomidou.mybatisplus.core.conditions.query.LambdaQueryWrapper;
import com.fasterxml.jackson.core.type.TypeReference;
import com.fasterxml.jackson.databind.ObjectMapper;
import com.ting.common.exception.BizException;
import com.ting.user.dto.HomeResponse;
import com.ting.user.dto.TodayBusiness;
import com.ting.user.entity.UserAuth;
import com.ting.user.entity.UserSetting;
import com.ting.user.mapper.SysUserMapper;
import com.ting.user.mapper.UserAuthMapper;
import com.ting.user.mapper.UserSettingMapper;
import lombok.RequiredArgsConstructor;
import org.springframework.stereotype.Service;
import org.springframework.util.StringUtils;

import java.util.LinkedHashMap;
import java.util.Map;

/**
 * 工作台首页：课内 BFF 聚合订单当日统计 + 司机 settings；此处同进程拼装。
 */
@Service
@RequiredArgsConstructor
public class HomeService {

    private final SysUserMapper sysUserMapper;
    private final UserSettingMapper userSettingMapper;
    private final UserAuthMapper userAuthMapper;
    private final ObjectMapper objectMapper;
    private final TodayBusinessProvider todayBusinessProvider;

    public HomeResponse home(Long userId) {
        if (userId == null || userId < 1) {
            throw new BizException(401, "未登录");
        }
        if (sysUserMapper.selectById(userId) == null) {
            throw new BizException("用户不存在");
        }

        HomeResponse resp = new HomeResponse();
        resp.setSettings(loadSettings(userId));
        resp.setBusiness(todayBusinessProvider.today(userId));

        UserAuth auth = userAuthMapper.selectOne(new LambdaQueryWrapper<UserAuth>()
                .eq(UserAuth::getUserId, userId));
        if (auth != null) {
            resp.setAuthStatus(auth.getStatus());
            resp.setFaceEnrolled(auth.getFaceEnrolled() != null && auth.getFaceEnrolled() == 1);
        } else {
            resp.setFaceEnrolled(false);
        }
        return resp;
    }

    private Map<String, Object> loadSettings(Long userId) {
        UserSetting row = userSettingMapper.selectOne(new LambdaQueryWrapper<UserSetting>()
                .eq(UserSetting::getUserId, userId));
        Map<String, Object> defaults = defaultSettings();
        if (row == null || !StringUtils.hasText(row.getSettings())) {
            return defaults;
        }
        try {
            Map<String, Object> parsed = objectMapper.readValue(
                    row.getSettings(), new TypeReference<Map<String, Object>>() {});
            defaults.putAll(parsed);
            normalizeBooleans(defaults);
            return defaults;
        } catch (Exception e) {
            return defaults;
        }
    }

    private static Map<String, Object> defaultSettings() {
        Map<String, Object> m = new LinkedHashMap<>();
        m.put("autoAccept", false);
        m.put("orientation", false);
        m.put("listenOrder", true);
        m.put("minMileage", 0);
        m.put("range", 5);
        m.put("notify", true);
        m.put("theme", "system");
        return m;
    }

    /** 课内 0/1 → boolean，便于前端直接用 */
    private static void normalizeBooleans(Map<String, Object> m) {
        for (String key : new String[]{"autoAccept", "orientation", "listenOrder", "notify"}) {
            Object v = m.get(key);
            if (v instanceof Number n) {
                m.put(key, n.intValue() == 1);
            } else if (v instanceof String s) {
                if ("1".equals(s) || "true".equalsIgnoreCase(s)) {
                    m.put(key, true);
                } else if ("0".equals(s) || "false".equalsIgnoreCase(s)) {
                    m.put(key, false);
                }
            }
        }
    }
}
