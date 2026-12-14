package com.ting.gateway.auth;

import com.ting.common.core.auth.AuthConstants;
import com.ting.common.core.auth.GatewaySigner;
import com.ting.common.core.auth.TokenHasher;
import com.ting.common.core.result.ErrorCode;
import com.ting.common.core.result.R;
import com.ting.common.core.trace.TraceContext;
import lombok.extern.slf4j.Slf4j;
import org.springframework.cloud.gateway.filter.GatewayFilterChain;
import org.springframework.cloud.gateway.filter.GlobalFilter;
import org.springframework.core.Ordered;
import org.springframework.data.redis.core.ReactiveHashOperations;
import org.springframework.data.redis.core.ReactiveStringRedisTemplate;
import org.springframework.data.redis.core.script.RedisScript;
import org.springframework.http.HttpCookie;
import org.springframework.http.HttpHeaders;
import org.springframework.http.HttpStatusCode;
import org.springframework.http.MediaType;
import org.springframework.http.server.reactive.ServerHttpRequest;
import org.springframework.http.server.reactive.ServerHttpResponse;
import org.springframework.stereotype.Component;
import org.springframework.util.StringUtils;
import org.springframework.web.server.ServerWebExchange;
import org.springframework.web.util.pattern.PathPattern;
import org.springframework.web.util.pattern.PathPatternParser;
import reactor.core.publisher.Mono;
import tools.jackson.databind.json.JsonMapper;

import java.net.InetAddress;
import java.net.InetSocketAddress;
import java.util.List;
import java.util.Map;

/**
 * 网关鉴权：
 * 1. 生成链路号；
 * 2. 删掉客户端伪造的用户头；
 * 3. 白名单直接放行，其余从 Cookie 或 Bearer 取 Token，到 Redis 查会话并顺延过期时间；
 * 4. 写入真实用户头并签名，下游据此识别用户。
 */
@Slf4j
@Component
public class AuthGlobalFilter implements GlobalFilter, Ordered {

    private static final List<String> INTERNAL_HEADERS = List.of(
            AuthConstants.HEADER_USER_ID,
            AuthConstants.HEADER_TOKEN_HASH,
            AuthConstants.HEADER_GATEWAY_TS,
            AuthConstants.HEADER_GATEWAY_SIGN,
            AuthConstants.HEADER_TRACE_ID,
            AuthConstants.HEADER_CLIENT_IP);

    /** 会话还在才更新最后访问时间并顺延；不能用 HSET + EXPIRE 两步，踢人后会把已删的 key 写回来 */
    private static final RedisScript<Long> TOUCH_SESSION = RedisScript.of("""
            if redis.call('exists', KEYS[1]) == 1 then
              redis.call('hset', KEYS[1], ARGV[1], ARGV[2])
              redis.call('pexpire', KEYS[1], ARGV[3])
              return 1
            end
            return 0
            """, Long.class);

    private final GatewayAuthProperties properties;
    private final ReactiveStringRedisTemplate redis;
    private final JsonMapper jsonMapper;
    private final List<PathPattern> whitelist;

    public AuthGlobalFilter(GatewayAuthProperties properties, ReactiveStringRedisTemplate redis, JsonMapper jsonMapper) {
        this.properties = properties;
        this.redis = redis;
        this.jsonMapper = jsonMapper;
        this.whitelist = properties.getWhitelist().stream().map(PathPatternParser.defaultInstance::parse).toList();
    }

    @Override
    public int getOrder() {
        return -100;
    }

    @Override
    public Mono<Void> filter(ServerWebExchange exchange, GatewayFilterChain chain) {
        ServerHttpRequest request = exchange.getRequest();
        String traceId = TraceContext.newTraceId();
        exchange.getResponse().getHeaders().set(AuthConstants.HEADER_TRACE_ID, traceId);

        String token = resolveToken(request);
        if (isWhitelisted(request)) {
            // 白名单也可选带登录态（如 /oauth2/authorize：未登录由授权服务器跳登录页，已登录则带上用户）
            if (token == null) {
                return forward(exchange, chain, traceId, "", "");
            }
            return authenticate(exchange, chain, traceId, token, true);
        }
        if (token == null) {
            return reject(exchange, traceId, ErrorCode.UNAUTHORIZED.message());
        }
        return authenticate(exchange, chain, traceId, token, false);
    }

    /**
     * @param optionalAuth true 时会话无效则当匿名放行（白名单）；false 时会话无效直接 401
     */
    private Mono<Void> authenticate(ServerWebExchange exchange, GatewayFilterChain chain,
                                    String traceId, String token, boolean optionalAuth) {
        String tokenHash = TokenHasher.sha256Hex(token);
        String key = AuthConstants.REDIS_TOKEN + tokenHash;
        ReactiveHashOperations<String, String, String> hash = redis.opsForHash();
        return hash.entries(key)
                .collectMap(Map.Entry::getKey, Map.Entry::getValue)
                .flatMap(session -> {
                    String userId = session.get(AuthConstants.SESSION_USER_ID);
                    if (!StringUtils.hasText(userId)) {
                        return optionalAuth
                                ? forward(exchange, chain, traceId, "", "")
                                : reject(exchange, traceId, ErrorCode.UNAUTHORIZED.message());
                    }
                    long now = System.currentTimeMillis();
                    long expireAt = Long.parseLong(session.getOrDefault(AuthConstants.SESSION_EXPIRE_AT, "0"));
                    if (now > expireAt) {
                        Mono<Void> clear = redis.delete(key).then();
                        return optionalAuth
                                ? clear.then(forward(exchange, chain, traceId, "", ""))
                                : clear.then(reject(exchange, traceId, "登录已超过最长有效期，请重新登录"));
                    }
                    return redis.execute(TOUCH_SESSION, List.of(key), List.of(AuthConstants.SESSION_LAST_ACCESS_AT,
                                    String.valueOf(now), String.valueOf(properties.getIdleTimeout().toMillis())))
                            .next()
                            .defaultIfEmpty(0L)
                            .flatMap(touched -> {
                                if (touched == 1) {
                                    return forward(exchange, chain, traceId, userId, tokenHash);
                                }
                                return optionalAuth
                                        ? forward(exchange, chain, traceId, "", "")
                                        : reject(exchange, traceId, ErrorCode.UNAUTHORIZED.message());
                            });
                });
    }

    private boolean isWhitelisted(ServerHttpRequest request) {
        return whitelist.stream().anyMatch(pattern -> pattern.matches(request.getPath().pathWithinApplication()));
    }

    private static String resolveToken(ServerHttpRequest request) {
        String authorization = request.getHeaders().getFirst(HttpHeaders.AUTHORIZATION);
        if (authorization != null && authorization.startsWith(AuthConstants.BEARER_PREFIX)) {
            String token = authorization.substring(AuthConstants.BEARER_PREFIX.length()).trim();
            return token.isEmpty() ? null : token;
        }
        HttpCookie cookie = request.getCookies().getFirst(AuthConstants.ACCESS_TOKEN_COOKIE);
        return cookie == null || cookie.getValue().isBlank() ? null : cookie.getValue();
    }

    private Mono<Void> forward(ServerWebExchange exchange, GatewayFilterChain chain,
                               String traceId, String userId, String tokenHash) {
        long timestamp = System.currentTimeMillis();
        String signature = GatewaySigner.sign(properties.getSignSecret(), userId, tokenHash, timestamp);
        String clientIp = clientIp(exchange.getRequest());
        ServerHttpRequest mutated = exchange.getRequest().mutate().headers(headers -> {
            INTERNAL_HEADERS.forEach(headers::remove);
            if (!userId.isEmpty()) {
                headers.set(AuthConstants.HEADER_USER_ID, userId);
                headers.set(AuthConstants.HEADER_TOKEN_HASH, tokenHash);
            }
            headers.set(AuthConstants.HEADER_GATEWAY_TS, String.valueOf(timestamp));
            headers.set(AuthConstants.HEADER_GATEWAY_SIGN, signature);
            headers.set(AuthConstants.HEADER_TRACE_ID, traceId);
            headers.set(AuthConstants.HEADER_CLIENT_IP, clientIp);
        }).build();
        return chain.filter(exchange.mutate().request(mutated).build());
    }

    /**
     * 对端地址已由 {@link ClientAddressFilter} 按可信代理换成真实客户端。
     */
    private static String clientIp(ServerHttpRequest request) {
        InetSocketAddress remote = request.getRemoteAddress();
        if (remote == null || remote.getAddress() == null) {
            return "";
        }
        InetAddress address = remote.getAddress();
        return address.isLoopbackAddress() ? "127.0.0.1" : address.getHostAddress();
    }

    private Mono<Void> reject(ServerWebExchange exchange, String traceId, String message) {
        ServerHttpResponse response = exchange.getResponse();
        response.setStatusCode(HttpStatusCode.valueOf(ErrorCode.UNAUTHORIZED.httpStatus()));
        response.getHeaders().setContentType(MediaType.APPLICATION_JSON);
        R<Void> body = new R<>(ErrorCode.UNAUTHORIZED.code(), message, null, traceId);
        byte[] bytes = jsonMapper.writeValueAsBytes(body);
        return response.writeWith(Mono.just(response.bufferFactory().wrap(bytes)));
    }
}
