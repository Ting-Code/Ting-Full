package com.ting.gateway.auth;

import org.springframework.cloud.gateway.filter.GatewayFilterChain;
import org.springframework.cloud.gateway.filter.GlobalFilter;
import org.springframework.cloud.gateway.support.ipresolver.XForwardedRemoteAddressResolver;
import org.springframework.core.Ordered;
import org.springframework.stereotype.Component;
import org.springframework.web.server.ServerWebExchange;
import reactor.core.publisher.Mono;

import java.net.InetSocketAddress;

/**
 * 网关前面有 Nginx 等反向代理时，把请求的对端地址换成真实客户端，后面的限流、鉴权、日志都按它算。
 * 只信任最右边 N 跳代理追加的 X-Forwarded-For；客户端自己填的值在更左边，不会被采用。
 * N 为 0（默认）时不看 X-Forwarded-For，用 TCP 对端地址。
 */
@Component
public class ClientAddressFilter implements GlobalFilter, Ordered {

    /** 要排在 Sentinel 网关过滤器前面，按 IP 限流才拿到真实地址 */
    public static final int ORDER = Ordered.HIGHEST_PRECEDENCE;

    private final XForwardedRemoteAddressResolver resolver;

    public ClientAddressFilter(GatewayAuthProperties properties) {
        int hops = properties.getTrustedProxyHops();
        this.resolver = hops > 0 ? XForwardedRemoteAddressResolver.maxTrustedIndex(hops) : null;
    }

    @Override
    public int getOrder() {
        return ORDER;
    }

    @Override
    public Mono<Void> filter(ServerWebExchange exchange, GatewayFilterChain chain) {
        if (resolver == null) {
            return chain.filter(exchange);
        }
        InetSocketAddress client = resolver.resolve(exchange);
        if (client == null || client.equals(exchange.getRequest().getRemoteAddress())) {
            return chain.filter(exchange);
        }
        return chain.filter(exchange.mutate().request(r -> r.remoteAddress(client)).build());
    }
}
