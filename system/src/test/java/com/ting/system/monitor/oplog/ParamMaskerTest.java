package com.ting.system.monitor.oplog;

import org.junit.jupiter.api.Test;
import tools.jackson.databind.json.JsonMapper;

import java.util.LinkedHashMap;
import java.util.List;
import java.util.Map;

import static org.assertj.core.api.Assertions.assertThat;

class ParamMaskerTest {

    private final ParamMasker masker = new ParamMasker(JsonMapper.builder().build());

    record ResetRequest(String password, String remark) {
    }

    record Nested(List<Map<String, String>> items) {
    }

    @Test
    void masksSensitiveFieldsAtAnyDepth() {
        Map<String, Object> params = new LinkedHashMap<>();
        params.put("id", 5);
        params.put("request", new ResetRequest("Secret123", "备注"));
        params.put("nested", new Nested(List.of(Map.of("accessToken", "abc", "name", "x"))));

        String json = masker.toJson(params);

        assertThat(json).doesNotContain("Secret123").doesNotContain("\"abc\"");
        assertThat(json).contains("\"password\":\"******\"", "\"accessToken\":\"******\"", "\"remark\":\"备注\"",
                "\"id\":5");
    }

    @Test
    void roleCodeIsNotTreatedAsSecret() {
        assertThat(masker.toJson(Map.of("code", "admin"))).contains("admin");
        assertThat(ParamMasker.isSensitive("captchaCode")).isTrue();
        assertThat(ParamMasker.isSensitive("newPassword")).isTrue();
    }

    @Test
    void longParamsAreTruncated() {
        String json = masker.toJson(Map.of("remark", "x".repeat(ParamMasker.MAX_LENGTH * 2)));

        assertThat(json).hasSize(ParamMasker.MAX_LENGTH + ParamMasker.TRUNCATED.length()).endsWith(ParamMasker.TRUNCATED);
    }

    @Test
    void emptyParamsGiveEmptyString() {
        assertThat(masker.toJson(Map.of())).isEmpty();
    }
}
