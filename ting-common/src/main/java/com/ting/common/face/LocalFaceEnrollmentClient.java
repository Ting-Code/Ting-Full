package com.ting.common.face;

import com.ting.common.exception.BizException;
import org.springframework.stereotype.Component;
import org.springframework.util.StringUtils;

/**
 * 本地桩：校验入参后视为建档成功（不调云厂商，省钱学习用）。
 */
@Component
public class LocalFaceEnrollmentClient implements FaceEnrollmentClient {

    @Override
    public void enroll(String personId, String personName, Long gender, String imageBase64) {
        if (!StringUtils.hasText(personId)) {
            throw new BizException("人员 ID 不能为空");
        }
        if (!StringUtils.hasText(personName)) {
            throw new BizException("姓名不能为空");
        }
        if (!StringUtils.hasText(imageBase64) || imageBase64.length() < 32) {
            throw new BizException("面部照片无效");
        }
        // 正式环境在此调用腾讯云 IAI CreatePerson
    }
}
