package com.ting.common.security;

import lombok.Data;
import org.springframework.boot.context.properties.ConfigurationProperties;

import java.time.Duration;
import java.util.ArrayList;
import java.util.List;

@Data
@ConfigurationProperties(prefix = "app.security")
public class SecurityProperties {

    /** 与网关相同的签名密钥，生产环境从环境变量注入 */
    private String gatewaySignSecret;

    /** 网关签名允许的时钟偏差 */
    private Duration signMaxSkew = Duration.ofMinutes(5);

    /** 不需要登录的路径（业务服务内部路径，不带网关前缀） */
    private List<String> permitPaths = new ArrayList<>();
}
