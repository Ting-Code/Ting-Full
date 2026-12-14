package com.ting.system.oauth;

import lombok.Data;
import org.springframework.boot.context.properties.ConfigurationProperties;

@Data
@ConfigurationProperties(prefix = "app.oauth")
public class OAuthProperties {

    /** 对外 Issuer（经网关），写入 Token iss 与发现文档 */
    private String issuer = "http://127.0.0.1:8080/api/system";

    /** 未登录时跳转的前端登录地址（会附带 redirect 回授权 URL） */
    private String loginUrl = "http://127.0.0.1:5173/login";

    private String demoClientId = "demo-app";

    private String demoRedirectUri = "http://127.0.0.1:5174/callback";
}
