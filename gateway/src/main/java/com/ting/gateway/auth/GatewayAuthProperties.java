package com.ting.gateway.auth;

import lombok.Data;
import org.springframework.boot.context.properties.ConfigurationProperties;

import java.time.Duration;
import java.util.ArrayList;
import java.util.List;

@Data
@ConfigurationProperties(prefix = "app.gateway")
public class GatewayAuthProperties {

    /** 给下游签名的密钥，与业务服务 app.security.gateway-sign-secret 相同 */
    private String signSecret;

    /** 无操作多久过期；每次请求顺延 */
    private Duration idleTimeout = Duration.ofHours(2);

    /** 不需要登录的路径（对外路径，带 /api/服务名 前缀） */
    private List<String> whitelist = new ArrayList<>();

    /**
     * 网关前面有几层可信反向代理。直连为 0；前面一层 Nginx 为 1。
     * 大于 0 时网关端口不能对外暴露，否则客户端可以直连并伪造 X-Forwarded-For。
     */
    private int trustedProxyHops = 0;
}
