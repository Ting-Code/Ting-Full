package com.ting.system.oauth;

import com.nimbusds.jose.jwk.source.JWKSource;
import com.nimbusds.jose.proc.SecurityContext;
import com.ting.common.security.LoginUser;
import com.ting.common.security.LoginUserLoader;
import com.ting.common.security.SecurityProperties;
import com.ting.common.security.web.GatewayAuthFilter;
import com.ting.common.security.web.SecurityResponseWriter;
import lombok.RequiredArgsConstructor;
import org.springframework.context.annotation.Bean;
import org.springframework.context.annotation.Configuration;
import org.springframework.core.annotation.Order;
import org.springframework.jdbc.core.JdbcTemplate;
import org.springframework.security.config.Customizer;
import org.springframework.security.config.annotation.web.builders.HttpSecurity;
import org.springframework.security.config.annotation.web.configuration.OAuth2AuthorizationServerConfiguration;
import org.springframework.security.config.annotation.web.configurers.oauth2.server.authorization.OAuth2AuthorizationServerConfigurer;
import org.springframework.security.config.http.SessionCreationPolicy;
import org.springframework.security.oauth2.core.oidc.OidcScopes;
import org.springframework.security.oauth2.jwt.JwtDecoder;
import org.springframework.security.oauth2.server.authorization.JdbcOAuth2AuthorizationConsentService;
import org.springframework.security.oauth2.server.authorization.JdbcOAuth2AuthorizationService;
import org.springframework.security.oauth2.server.authorization.OAuth2AuthorizationConsentService;
import org.springframework.security.oauth2.server.authorization.OAuth2AuthorizationService;
import org.springframework.security.oauth2.server.authorization.client.JdbcRegisteredClientRepository;
import org.springframework.security.oauth2.server.authorization.client.RegisteredClientRepository;
import org.springframework.security.oauth2.server.authorization.settings.AuthorizationServerSettings;
import org.springframework.security.oauth2.server.authorization.token.JwtEncodingContext;
import org.springframework.security.oauth2.server.authorization.token.OAuth2TokenCustomizer;
import org.springframework.security.web.SecurityFilterChain;
import org.springframework.security.web.csrf.CsrfFilter;
import org.springframework.web.util.UriComponentsBuilder;

/**
 * OAuth2 / OIDC 授权服务器：授权码 + PKCE，供第二个系统单点登录。
 * 用户登录态复用现有 Redis Token（经网关 Cookie）；客户端与 JWK 落库，重启可续。
 */
@Configuration
@RequiredArgsConstructor
public class AuthorizationServerConfig {

    private final OAuthProperties oauthProperties;
    private final SecurityProperties securityProperties;
    private final LoginUserLoader loginUserLoader;
    private final SecurityResponseWriter responseWriter;
    private final OAuthJwkStore jwkStore;

    @Bean
    @Order(1)
    SecurityFilterChain authorizationServerSecurityFilterChain(HttpSecurity http) throws Exception {
        OAuth2AuthorizationServerConfigurer authorizationServer = new OAuth2AuthorizationServerConfigurer();

        http
                .securityMatcher(authorizationServer.getEndpointsMatcher())
                .with(authorizationServer, configurer -> configurer.oidc(Customizer.withDefaults()))
                .authorizeHttpRequests(auth -> auth.anyRequest().authenticated())
                .sessionManagement(session -> session.sessionCreationPolicy(SessionCreationPolicy.STATELESS))
                .csrf(csrf -> csrf.ignoringRequestMatchers(
                        "/oauth2/token", "/oauth2/introspect", "/oauth2/revoke"))
                .exceptionHandling(ex -> ex.authenticationEntryPoint((request, response, exception) -> {
                    String returnTo = oauthProperties.getIssuer()
                            + request.getRequestURI()
                            + (request.getQueryString() == null ? "" : "?" + request.getQueryString());
                    String login = UriComponentsBuilder
                            .fromUriString(oauthProperties.getLoginUrl())
                            .queryParam("redirect", returnTo)
                            .build()
                            .toUriString();
                    response.sendRedirect(login);
                }))
                .addFilterBefore(new GatewayAuthFilter(securityProperties, loginUserLoader, responseWriter),
                        CsrfFilter.class);

        return http.build();
    }

    @Bean
    RegisteredClientRepository registeredClientRepository(JdbcTemplate jdbcTemplate) {
        JdbcRegisteredClientRepository repository = new JdbcRegisteredClientRepository(jdbcTemplate);
        if (repository.findByClientId(oauthProperties.getDemoClientId()) == null) {
            repository.save(DemoRegisteredClients.demoApp(oauthProperties));
        }
        return repository;
    }

    @Bean
    OAuth2AuthorizationService authorizationService(JdbcTemplate jdbcTemplate,
                                                    RegisteredClientRepository registeredClientRepository) {
        return new JdbcOAuth2AuthorizationService(jdbcTemplate, registeredClientRepository);
    }

    @Bean
    OAuth2AuthorizationConsentService authorizationConsentService(JdbcTemplate jdbcTemplate,
                                                                  RegisteredClientRepository registeredClientRepository) {
        return new JdbcOAuth2AuthorizationConsentService(jdbcTemplate, registeredClientRepository);
    }

    @Bean
    AuthorizationServerSettings authorizationServerSettings() {
        return AuthorizationServerSettings.builder()
                .issuer(oauthProperties.getIssuer())
                .build();
    }

    @Bean
    JWKSource<SecurityContext> jwkSource() {
        return jwkStore.jwkSource();
    }

    @Bean
    JwtDecoder jwtDecoder(JWKSource<SecurityContext> jwkSource) {
        return OAuth2AuthorizationServerConfiguration.jwtDecoder(jwkSource);
    }

    @Bean
    OAuth2TokenCustomizer<JwtEncodingContext> oidcTokenCustomizer() {
        return context -> {
            if (context.getPrincipal().getPrincipal() instanceof LoginUser user) {
                context.getClaims().claim("uid", user.userId());
                context.getClaims().claim("username", user.username());
                if (context.getAuthorizedScopes().contains(OidcScopes.PROFILE)) {
                    context.getClaims().claim("name", user.username());
                }
            }
        };
    }
}