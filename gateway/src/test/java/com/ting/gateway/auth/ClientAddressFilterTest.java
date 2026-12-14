package com.ting.gateway.auth;

import org.junit.jupiter.api.Test;
import org.springframework.mock.http.server.reactive.MockServerHttpRequest;
import org.springframework.mock.web.server.MockServerWebExchange;
import org.springframework.web.server.ServerWebExchange;
import reactor.core.publisher.Mono;

import java.net.InetSocketAddress;
import java.util.concurrent.atomic.AtomicReference;

import static org.assertj.core.api.Assertions.assertThat;

class ClientAddressFilterTest {

    private static final InetSocketAddress NGINX = new InetSocketAddress("172.18.0.5", 40000);

    @Test
    void directModeIgnoresForwardedHeader() {
        assertThat(resolve(0, "6.6.6.6")).isEqualTo("172.18.0.5");
    }

    @Test
    void oneTrustedHopTakesAddressAppendedByProxy() {
        assertThat(resolve(1, "203.0.113.9")).isEqualTo("203.0.113.9");
    }

    @Test
    void forgedLeftmostValueIsIgnored() {
        // 客户端自己带了 X-Forwarded-For: 6.6.6.6，Nginx 在后面追加了真实地址
        assertThat(resolve(1, "6.6.6.6, 203.0.113.9")).isEqualTo("203.0.113.9");
    }

    @Test
    void missingHeaderFallsBackToPeer() {
        assertThat(resolve(1, null)).isEqualTo("172.18.0.5");
    }

    private static String resolve(int hops, String forwardedFor) {
        GatewayAuthProperties properties = new GatewayAuthProperties();
        properties.setTrustedProxyHops(hops);
        MockServerHttpRequest.BaseBuilder<?> request = MockServerHttpRequest.get("/api/system/auth/captcha")
                .remoteAddress(NGINX);
        if (forwardedFor != null) {
            request.header("X-Forwarded-For", forwardedFor);
        }
        AtomicReference<ServerWebExchange> seen = new AtomicReference<>();
        new ClientAddressFilter(properties)
                .filter(MockServerWebExchange.from(request), exchange -> {
                    seen.set(exchange);
                    return Mono.empty();
                })
                .block();
        return seen.get().getRequest().getRemoteAddress().getAddress().getHostAddress();
    }
}
