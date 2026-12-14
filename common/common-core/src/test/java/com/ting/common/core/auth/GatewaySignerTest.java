package com.ting.common.core.auth;

import org.junit.jupiter.api.Test;

import static org.assertj.core.api.Assertions.assertThat;

class GatewaySignerTest {

    private static final String SECRET = "test-secret";
    private static final long TS = 1_700_000_000_000L;

    @Test
    void signatureVerifiesWithSameInput() {
        String sign = GatewaySigner.sign(SECRET, "1", "hash", TS);

        assertThat(GatewaySigner.verify(SECRET, "1", "hash", TS, sign)).isTrue();
    }

    @Test
    void tamperedUserOrTimestampFails() {
        String sign = GatewaySigner.sign(SECRET, "1", "hash", TS);

        assertThat(GatewaySigner.verify(SECRET, "2", "hash", TS, sign)).isFalse();
        assertThat(GatewaySigner.verify(SECRET, "1", "other", TS, sign)).isFalse();
        assertThat(GatewaySigner.verify(SECRET, "1", "hash", TS + 1, sign)).isFalse();
    }

    @Test
    void wrongSecretOrMissingSignatureFails() {
        String sign = GatewaySigner.sign(SECRET, "1", "hash", TS);

        assertThat(GatewaySigner.verify("another-secret", "1", "hash", TS, sign)).isFalse();
        assertThat(GatewaySigner.verify(SECRET, "1", "hash", TS, null)).isFalse();
    }

    @Test
    void anonymousRequestTreatsNullAsEmpty() {
        String sign = GatewaySigner.sign(SECRET, null, null, TS);

        assertThat(GatewaySigner.verify(SECRET, "", "", TS, sign)).isTrue();
    }
}
