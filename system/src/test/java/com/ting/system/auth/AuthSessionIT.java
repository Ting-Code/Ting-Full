package com.ting.system.auth;

import com.ting.common.core.auth.AuthConstants;
import com.ting.common.core.auth.GatewaySigner;
import com.ting.common.core.auth.TokenHasher;
import com.ting.system.auth.service.TokenService;
import org.junit.jupiter.api.Test;
import org.springframework.beans.factory.annotation.Autowired;
import org.springframework.boot.test.context.SpringBootTest;
import org.springframework.boot.test.web.server.LocalServerPort;
import org.springframework.data.redis.core.StringRedisTemplate;
import org.springframework.http.HttpHeaders;
import org.springframework.http.MediaType;
import org.springframework.test.context.DynamicPropertyRegistry;
import org.springframework.test.context.DynamicPropertySource;
import org.testcontainers.containers.GenericContainer;
import org.testcontainers.containers.MySQLContainer;
import org.testcontainers.junit.jupiter.Container;
import org.testcontainers.junit.jupiter.Testcontainers;
import org.testcontainers.utility.DockerImageName;
import tools.jackson.databind.JsonNode;
import tools.jackson.databind.json.JsonMapper;

import java.net.URI;
import java.net.http.HttpClient;
import java.net.http.HttpRequest;
import java.net.http.HttpResponse;
import java.time.Duration;
import java.util.Map;

import static org.assertj.core.api.Assertions.assertThat;

/**
 * 登录 → /auth/me → 踢人 → 会话从 Redis 消失（网关侧会因此 401）。
 * 本机无 Docker 时整类跳过，不阻塞日常 {@code mvn test}。
 */
@SpringBootTest(webEnvironment = SpringBootTest.WebEnvironment.RANDOM_PORT)
@Testcontainers(disabledWithoutDocker = true)
class AuthSessionIT {

    private static final String SIGN_SECRET = "it-test-gateway-sign-secret-change-me";
    private static final JsonMapper JSON = JsonMapper.builder().build();
    private static final HttpClient HTTP = HttpClient.newBuilder().connectTimeout(Duration.ofSeconds(10)).build();

    @Container
    @SuppressWarnings("resource")
    static final MySQLContainer<?> MYSQL = new MySQLContainer<>(DockerImageName.parse("mysql:8.4"))
            .withDatabaseName("admin")
            .withUsername("root")
            .withPassword("test");

    @Container
    @SuppressWarnings("resource")
    static final GenericContainer<?> REDIS = new GenericContainer<>(DockerImageName.parse("redis:7.4-alpine"))
            .withExposedPorts(6379);

    @DynamicPropertySource
    static void registerProps(DynamicPropertyRegistry registry) {
        registry.add("spring.datasource.url", MYSQL::getJdbcUrl);
        registry.add("spring.datasource.username", MYSQL::getUsername);
        registry.add("spring.datasource.password", MYSQL::getPassword);
        registry.add("spring.data.redis.host", REDIS::getHost);
        registry.add("spring.data.redis.port", () -> REDIS.getMappedPort(6379));
        registry.add("spring.data.redis.password", () -> "");
        registry.add("spring.cloud.nacos.discovery.enabled", () -> "false");
        registry.add("spring.cloud.nacos.config.enabled", () -> "false");
        registry.add("spring.cloud.nacos.config.import-check.enabled", () -> "false");
        registry.add("app.security.gateway-sign-secret", () -> SIGN_SECRET);
        registry.add("app.oauth.issuer", () -> "http://127.0.0.1:8080/api/system");
    }

    @LocalServerPort
    int port;

    @Autowired
    StringRedisTemplate redis;

    @Autowired
    TokenService tokenService;

    @Test
    void loginAccessKickRemovesSession() throws Exception {
        Session victim = loginCli("admin", "admin123");
        JsonNode me = getJson("/auth/me", victim.userId(), victim.tokenHash(), 200);
        assertThat(me.path("code").asInt()).isEqualTo(0);
        assertThat(me.path("data").path("user").path("username").asString()).isEqualTo("admin");

        Session operator = loginCli("admin", "admin123");
        assertThat(tokenService.find(victim.tokenHash())).isNotEmpty();

        HttpResponse<String> kick = request("DELETE", "/online/" + victim.tokenHash(),
                operator.userId(), operator.tokenHash(), null, 200);
        JsonNode kickBody = JSON.readTree(kick.body());
        assertThat(kickBody.path("code").asInt()).isEqualTo(0);

        assertThat(tokenService.find(victim.tokenHash())).isEmpty();
        assertThat(Boolean.TRUE.equals(redis.hasKey(AuthConstants.REDIS_TOKEN + victim.tokenHash()))).isFalse();
        // 网关查不到会话会 401；system 只信签名头，此处以 Redis 会话已删为准
        assertThat(tokenService.find(operator.tokenHash())).isNotEmpty();
    }

    private Session loginCli(String username, String password) throws Exception {
        JsonNode captcha = getJson("/auth/captcha", null, null, 200);
        String captchaId = captcha.path("data").path("captchaId").asString();
        String captchaCode = redis.opsForValue().get(AuthConstants.REDIS_CAPTCHA + captchaId);
        assertThat(captchaCode).isNotBlank();

        String body = JSON.writeValueAsString(Map.of(
                "username", username,
                "password", password,
                "captchaId", captchaId,
                "captchaCode", captchaCode,
                "client", "CLI"));
        HttpResponse<String> response = request("POST", "/auth/login", null, null, body, 200);
        JsonNode json = JSON.readTree(response.body());
        assertThat(json.path("code").asInt()).isEqualTo(0);
        String token = json.path("data").path("token").asString();
        assertThat(token).isNotBlank();
        String tokenHash = TokenHasher.sha256Hex(token);
        Map<String, String> session = tokenService.find(tokenHash);
        assertThat(session).containsKey(AuthConstants.SESSION_USER_ID);
        return new Session(session.get(AuthConstants.SESSION_USER_ID), tokenHash, token);
    }

    private JsonNode getJson(String path, String userId, String tokenHash, int status) throws Exception {
        HttpResponse<String> response = request("GET", path, userId, tokenHash, null, status);
        return JSON.readTree(response.body());
    }

    private HttpResponse<String> request(String method, String path, String userId, String tokenHash,
                                         String jsonBody, int expectedStatus) throws Exception {
        long ts = System.currentTimeMillis();
        String sign = GatewaySigner.sign(SIGN_SECRET, userId, tokenHash, ts);
        HttpRequest.Builder builder = HttpRequest.newBuilder(URI.create("http://127.0.0.1:" + port + path))
                .timeout(Duration.ofSeconds(30))
                .header(AuthConstants.HEADER_GATEWAY_TS, String.valueOf(ts))
                .header(AuthConstants.HEADER_GATEWAY_SIGN, sign)
                // 让 Security CSRF 忽略：Bearer 不会被浏览器自动带上
                .header(HttpHeaders.AUTHORIZATION, AuthConstants.BEARER_PREFIX + (tokenHash == null ? "anon" : tokenHash));
        if (userId != null) {
            builder.header(AuthConstants.HEADER_USER_ID, userId);
        }
        if (tokenHash != null) {
            builder.header(AuthConstants.HEADER_TOKEN_HASH, tokenHash);
        }
        if (jsonBody != null) {
            builder.header(HttpHeaders.CONTENT_TYPE, MediaType.APPLICATION_JSON_VALUE)
                    .method(method, HttpRequest.BodyPublishers.ofString(jsonBody));
        } else if ("DELETE".equals(method) || "POST".equals(method) || "PUT".equals(method)) {
            builder.method(method, HttpRequest.BodyPublishers.noBody());
        } else {
            builder.GET();
        }
        HttpResponse<String> response = HTTP.send(builder.build(), HttpResponse.BodyHandlers.ofString());
        assertThat(response.statusCode()).as("body=%s", response.body()).isEqualTo(expectedStatus);
        return response;
    }

    private record Session(String userId, String tokenHash, String token) {
    }
}