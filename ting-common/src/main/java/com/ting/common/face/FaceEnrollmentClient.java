package com.ting.common.face;

/**
 * 人脸建档抽象：课内腾讯云 IAI CreatePerson；本仓库默认可本地桩。
 */
public interface FaceEnrollmentClient {

    /**
     * @param personId 业务侧人员 ID（对照 driverId）
     * @param personName 姓名
     * @param gender 1男 2女，可 null
     * @param imageBase64 面部照片 Base64（可无 data: 前缀）
     */
    void enroll(String personId, String personName, Long gender, String imageBase64);
}
