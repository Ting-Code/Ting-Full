package com.ting.system.oauth;

import org.junit.jupiter.api.Test;
import org.springframework.security.oauth2.core.AuthorizationGrantType;
import org.springframework.security.oauth2.core.ClientAuthenticationMethod;
import org.springframework.security.oauth2.server.authorization.client.RegisteredClient;

import static org.assertj.core.api.Assertions.assertThat;

class OAuthClientSettingsTest {

    @Test
    void demoClientRequiresPkceAndUsesAuthCode() {
        OAuthProperties props = new OAuthProperties();
        RegisteredClient client = DemoRegisteredClients.demoApp(props);

        assertThat(client.getId()).isEqualTo(DemoRegisteredClients.DEMO_ROW_ID);
        assertThat(client.getClientId()).isEqualTo(props.getDemoClientId());
        assertThat(client.getClientAuthenticationMethods()).containsExactly(ClientAuthenticationMethod.NONE);
        assertThat(client.getAuthorizationGrantTypes()).contains(AuthorizationGrantType.AUTHORIZATION_CODE);
        assertThat(client.getClientSettings().isRequireProofKey()).isTrue();
        assertThat(client.getClientSettings().isRequireAuthorizationConsent()).isFalse();
        assertThat(client.getRedirectUris()).contains(props.getDemoRedirectUri());
        assertThat(client.getScopes()).contains("openid", "profile");
    }
}