package com.ting.system.oauth;

import com.nimbusds.jose.jwk.JWK;
import com.nimbusds.jose.jwk.JWKSet;
import com.nimbusds.jose.jwk.RSAKey;
import com.nimbusds.jose.jwk.source.ImmutableJWKSet;
import com.nimbusds.jose.jwk.source.JWKSource;
import com.nimbusds.jose.proc.SecurityContext;
import lombok.RequiredArgsConstructor;
import lombok.extern.slf4j.Slf4j;
import org.springframework.jdbc.core.JdbcTemplate;
import org.springframework.stereotype.Component;

import java.security.KeyPair;
import java.security.KeyPairGenerator;
import java.security.interfaces.RSAPrivateKey;
import java.security.interfaces.RSAPublicKey;
import java.util.ArrayList;
import java.util.List;
import java.util.UUID;

/**
 * 把 RSA 签名密钥存在 {@code oauth_jwk}：进程重启后旧 access_token / id_token 仍能验签。
 */
@Slf4j
@Component
@RequiredArgsConstructor
public class OAuthJwkStore {

    private final JdbcTemplate jdbcTemplate;

    public JWKSource<SecurityContext> jwkSource() {
        List<String> jsonList = jdbcTemplate.query(
                "SELECT jwk_json FROM oauth_jwk ORDER BY id",
                (rs, rowNum) -> rs.getString(1));
        if (jsonList.isEmpty()) {
            RSAKey created = generateRsa();
            jdbcTemplate.update(
                    "INSERT INTO oauth_jwk (kid, jwk_json) VALUES (?, ?)",
                    created.getKeyID(),
                    created.toJSONString());
            log.info("已生成并持久化 OAuth JWK kid={}", created.getKeyID());
            return new ImmutableJWKSet<>(new JWKSet(created));
        }
        try {
            List<JWK> keys = new ArrayList<>(jsonList.size());
            for (String json : jsonList) {
                keys.add(JWK.parse(json));
            }
            log.info("已从数据库加载 {} 个 OAuth JWK", keys.size());
            return new ImmutableJWKSet<>(new JWKSet(keys));
        } catch (Exception e) {
            throw new IllegalStateException("无法解析 oauth_jwk 中的密钥", e);
        }
    }

    static RSAKey generateRsa() {
        try {
            KeyPairGenerator generator = KeyPairGenerator.getInstance("RSA");
            generator.initialize(2048);
            KeyPair keyPair = generator.generateKeyPair();
            return new RSAKey.Builder((RSAPublicKey) keyPair.getPublic())
                    .privateKey((RSAPrivateKey) keyPair.getPrivate())
                    .keyID(UUID.randomUUID().toString())
                    .build();
        } catch (Exception e) {
            throw new IllegalStateException("无法生成 OAuth RSA 密钥", e);
        }
    }
}