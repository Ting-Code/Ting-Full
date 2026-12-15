package com.ting.system.oauth;

import com.nimbusds.jose.jwk.RSAKey;
import org.junit.jupiter.api.Test;

import static org.assertj.core.api.Assertions.assertThat;

class OAuthJwkStoreTest {

    @Test
    void generatedJwkRoundTripKeepsPrivateKey() throws Exception {
        RSAKey original = OAuthJwkStore.generateRsa();
        RSAKey parsed = RSAKey.parse(original.toJSONString());

        assertThat(parsed.getKeyID()).isEqualTo(original.getKeyID());
        assertThat(parsed.toPublicJWK().toJSONObject())
                .containsKeys("kty", "n", "e", "kid");
        assertThat(parsed.toPrivateKey()).isNotNull();
    }
}