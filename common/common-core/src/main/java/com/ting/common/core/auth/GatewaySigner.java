package com.ting.common.core.auth;

import javax.crypto.Mac;
import javax.crypto.spec.SecretKeySpec;
import java.nio.charset.StandardCharsets;
import java.security.GeneralSecurityException;
import java.security.MessageDigest;
import java.util.Base64;

/**
 * 网关给转发的请求签名，业务服务验签：只有经过网关的请求，用户头才可信。
 * 签名内容是「用户编号:Token 哈希:时间戳」，匿名请求的前两段为空串。
 */
public final class GatewaySigner {

    private static final String ALGORITHM = "HmacSHA256";

    private GatewaySigner() {
    }

    public static String sign(String secret, String userId, String tokenHash, long timestampMillis) {
        String payload = nullToEmpty(userId) + ":" + nullToEmpty(tokenHash) + ":" + timestampMillis;
        try {
            Mac mac = Mac.getInstance(ALGORITHM);
            mac.init(new SecretKeySpec(secret.getBytes(StandardCharsets.UTF_8), ALGORITHM));
            byte[] digest = mac.doFinal(payload.getBytes(StandardCharsets.UTF_8));
            return Base64.getUrlEncoder().withoutPadding().encodeToString(digest);
        } catch (GeneralSecurityException e) {
            throw new IllegalStateException("网关签名失败", e);
        }
    }

    public static boolean verify(String secret, String userId, String tokenHash, long timestampMillis, String signature) {
        if (signature == null) {
            return false;
        }
        String expected = sign(secret, userId, tokenHash, timestampMillis);
        return MessageDigest.isEqual(
                expected.getBytes(StandardCharsets.UTF_8),
                signature.getBytes(StandardCharsets.UTF_8));
    }

    private static String nullToEmpty(String value) {
        return value == null ? "" : value;
    }
}
