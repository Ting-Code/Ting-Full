package com.ting.user.service;

import com.baomidou.mybatisplus.core.conditions.query.LambdaQueryWrapper;
import com.ting.common.exception.BizException;
import com.ting.user.dto.SubmitAuthRequest;
import com.ting.user.entity.UserAuth;
import com.ting.user.mapper.SysUserMapper;
import com.ting.user.mapper.UserAuthMapper;
import lombok.RequiredArgsConstructor;
import org.springframework.stereotype.Service;
import org.springframework.transaction.annotation.Transactional;
import org.springframework.util.StringUtils;

import java.time.LocalDate;

/**
 * 实名认证落库：对照课内 updateDriverAuth；本仓库独立申请表，userId 来自网关/Token。
 */
@Service
@RequiredArgsConstructor
public class AuthService {

    public static final int STATUS_PENDING = 1;
    public static final int STATUS_APPROVED = 2;
    public static final int STATUS_REJECTED = 3;

    private final UserAuthMapper userAuthMapper;
    private final SysUserMapper sysUserMapper;

    @Transactional(rollbackFor = Exception.class)
    public UserAuth submit(Long userId, SubmitAuthRequest req) {
        if (userId == null || userId < 1) {
            throw new BizException("未登录");
        }
        if (sysUserMapper.selectById(userId) == null) {
            throw new BizException("用户不存在");
        }

        UserAuth existing = userAuthMapper.selectOne(new LambdaQueryWrapper<UserAuth>()
                .eq(UserAuth::getUserId, userId));
        if (existing != null && existing.getStatus() != null && existing.getStatus() == STATUS_APPROVED) {
            throw new BizException("已通过实名，无需重复提交");
        }

        UserAuth auth = existing != null ? existing : new UserAuth();
        auth.setUserId(userId);
        auth.setRealName(req.getRealName().trim());
        auth.setSex(trimToNull(req.getSex()));
        auth.setBirthday(parseBirthday(req.getBirthday()));
        auth.setIdCardNo(req.getIdCardNo().trim());
        auth.setIdCardAddress(trimToNull(req.getIdCardAddress()));
        auth.setIdCardExpire(trimToNull(req.getIdCardExpire()));
        auth.setTel(req.getTel().trim());
        auth.setEmail(trimToNull(req.getEmail()));
        auth.setAddress(trimToNull(req.getAddress()));
        auth.setEmergencyName(trimToNull(req.getEmergencyName()));
        auth.setEmergencyTel(trimToNull(req.getEmergencyTel()));
        auth.setIdCardFront(req.getIdCardFront().trim());
        auth.setIdCardBack(req.getIdCardBack().trim());
        auth.setIdCardHolding(req.getIdCardHolding().trim());
        auth.setLicenseFront(req.getLicenseFront().trim());
        auth.setLicenseBack(req.getLicenseBack().trim());
        auth.setLicenseHolding(req.getLicenseHolding().trim());
        auth.setStatus(STATUS_PENDING);

        if (existing == null) {
            userAuthMapper.insert(auth);
        } else {
            userAuthMapper.updateById(auth);
        }
        return auth;
    }

    public UserAuth current(Long userId) {
        UserAuth auth = userAuthMapper.selectOne(new LambdaQueryWrapper<UserAuth>()
                .eq(UserAuth::getUserId, userId));
        if (auth == null) {
            throw new BizException("尚未提交实名认证");
        }
        return auth;
    }

    private static LocalDate parseBirthday(String raw) {
        if (!StringUtils.hasText(raw)) {
            return null;
        }
        try {
            return LocalDate.parse(raw.trim());
        } catch (Exception e) {
            throw new BizException("生日格式应为 yyyy-MM-dd");
        }
    }

    private static String trimToNull(String s) {
        if (!StringUtils.hasText(s)) {
            return null;
        }
        return s.trim();
    }
}
