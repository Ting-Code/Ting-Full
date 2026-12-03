package com.ting.user.service;

import com.baomidou.mybatisplus.core.conditions.query.LambdaQueryWrapper;
import com.ting.common.exception.BizException;
import com.ting.common.face.FaceEnrollmentClient;
import com.ting.user.dto.EnrollFaceRequest;
import com.ting.user.dto.SubmitAuthRequest;
import com.ting.user.entity.UserAuth;
import com.ting.user.mapper.SysUserMapper;
import com.ting.user.mapper.UserAuthMapper;
import lombok.RequiredArgsConstructor;
import org.springframework.stereotype.Service;
import org.springframework.transaction.annotation.Transactional;
import org.springframework.util.StringUtils;

import java.time.LocalDate;
import java.time.LocalDateTime;

/**
 * 实名认证落库 + 人脸建档：对照课内 updateDriverAuth / createDriverFaceModel。
 */
@Service
@RequiredArgsConstructor
public class AuthService {

    public static final int STATUS_PENDING = 1;
    public static final int STATUS_APPROVED = 2;
    public static final int STATUS_REJECTED = 3;

    private final UserAuthMapper userAuthMapper;
    private final SysUserMapper sysUserMapper;
    private final FaceEnrollmentClient faceEnrollmentClient;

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
            auth.setFaceEnrolled(0);
        }

        if (existing == null) {
            userAuthMapper.insert(auth);
        } else {
            userAuthMapper.updateById(auth);
        }
        return auth;
    }

    /**
     * 人脸建档：课内 CreatePerson + archive=1；本仓库写 face_enrolled。
     */
    @Transactional(rollbackFor = Exception.class)
    public UserAuth enrollFace(Long userId, EnrollFaceRequest req) {
        if (userId == null || userId < 1) {
            throw new BizException("未登录");
        }
        UserAuth auth = userAuthMapper.selectOne(new LambdaQueryWrapper<UserAuth>()
                .eq(UserAuth::getUserId, userId));
        if (auth == null) {
            throw new BizException("请先提交实名认证");
        }
        if (auth.getFaceEnrolled() != null && auth.getFaceEnrolled() == 1) {
            throw new BizException("人脸已建档");
        }

        String b64 = stripDataUrl(req.getPhotoBase64());
        Long gender = mapGender(auth.getSex());
        faceEnrollmentClient.enroll(String.valueOf(userId), auth.getRealName(), gender, b64);

        auth.setFaceEnrolled(1);
        auth.setFaceEnrolledAt(LocalDateTime.now());
        userAuthMapper.updateById(auth);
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

    private static String stripDataUrl(String raw) {
        if (!StringUtils.hasText(raw)) {
            return raw;
        }
        String s = raw.trim();
        int idx = s.indexOf("base64,");
        if (idx >= 0) {
            return s.substring(idx + "base64,".length());
        }
        return s;
    }

    private static Long mapGender(String sex) {
        if (!StringUtils.hasText(sex)) {
            return null;
        }
        String s = sex.trim();
        if (s.contains("男") || "1".equals(s) || "M".equalsIgnoreCase(s)) {
            return 1L;
        }
        if (s.contains("女") || "2".equals(s) || "F".equalsIgnoreCase(s)) {
            return 2L;
        }
        return null;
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
