package com.ting.system.monitor.oplog;

import lombok.RequiredArgsConstructor;
import lombok.extern.slf4j.Slf4j;
import org.springframework.stereotype.Component;
import tools.jackson.databind.JsonNode;
import tools.jackson.databind.json.JsonMapper;
import tools.jackson.databind.node.ArrayNode;
import tools.jackson.databind.node.ObjectNode;

import java.util.List;
import java.util.Locale;
import java.util.Map;
import java.util.Set;

/**
 * 把请求参数转成 JSON 存日志：密码、密钥、Token 一律打码，过长截断。
 */
@Slf4j
@Component
@RequiredArgsConstructor
public class ParamMasker {

    static final String MASK = "******";
    static final int MAX_LENGTH = 2000;
    static final String TRUNCATED = "...(已截断)";

    private static final List<String> SENSITIVE_PARTS = List.of("password", "secret", "token");
    private static final Set<String> SENSITIVE_NAMES = Set.of("captchacode");

    private final JsonMapper jsonMapper;

    public String toJson(Map<String, Object> params) {
        if (params.isEmpty()) {
            return "";
        }
        try {
            JsonNode tree = jsonMapper.valueToTree(params);
            mask(tree);
            String json = jsonMapper.writeValueAsString(tree);
            return json.length() <= MAX_LENGTH ? json : json.substring(0, MAX_LENGTH) + TRUNCATED;
        } catch (RuntimeException e) {
            log.warn("操作日志参数无法序列化", e);
            return "";
        }
    }

    static boolean isSensitive(String name) {
        String lower = name.toLowerCase(Locale.ROOT);
        return SENSITIVE_NAMES.contains(lower) || SENSITIVE_PARTS.stream().anyMatch(lower::contains);
    }

    private static void mask(JsonNode node) {
        if (node instanceof ObjectNode object) {
            List<String> names = object.properties().stream().map(Map.Entry::getKey).toList();
            for (String name : names) {
                if (isSensitive(name)) {
                    object.put(name, MASK);
                } else {
                    mask(object.get(name));
                }
            }
        } else if (node instanceof ArrayNode array) {
            array.forEach(ParamMasker::mask);
        }
    }
}
