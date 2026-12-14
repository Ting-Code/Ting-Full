package com.ting.common.redis;

import org.springframework.data.redis.core.StringRedisTemplate;
import tools.jackson.databind.json.JsonMapper;

import java.time.Duration;
import java.util.Optional;

/**
 * 在 Redis 里按 JSON 字符串存对象。只用字符串模板，Redis 里的值人能直接读。
 */
public class RedisJson {

    private final StringRedisTemplate redis;
    private final JsonMapper jsonMapper;

    public RedisJson(StringRedisTemplate redis, JsonMapper jsonMapper) {
        this.redis = redis;
        this.jsonMapper = jsonMapper;
    }

    public void set(String key, Object value, Duration ttl) {
        redis.opsForValue().set(key, jsonMapper.writeValueAsString(value), ttl);
    }

    public <T> Optional<T> get(String key, Class<T> type) {
        String json = redis.opsForValue().get(key);
        if (json == null) {
            return Optional.empty();
        }
        return Optional.of(jsonMapper.readValue(json, type));
    }

    public void delete(String key) {
        redis.delete(key);
    }
}
