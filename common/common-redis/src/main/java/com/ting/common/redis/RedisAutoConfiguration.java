package com.ting.common.redis;

import org.springframework.boot.autoconfigure.AutoConfiguration;
import org.springframework.boot.autoconfigure.condition.ConditionalOnMissingBean;
import org.springframework.context.annotation.Bean;
import org.springframework.data.redis.core.StringRedisTemplate;
import tools.jackson.databind.json.JsonMapper;

@AutoConfiguration(afterName = {
        "org.springframework.boot.data.redis.autoconfigure.DataRedisAutoConfiguration",
        "org.springframework.boot.jackson.autoconfigure.JacksonAutoConfiguration"
})
public class RedisAutoConfiguration {

    @Bean
    @ConditionalOnMissingBean
    public RedisJson redisJson(StringRedisTemplate stringRedisTemplate, JsonMapper jsonMapper) {
        return new RedisJson(stringRedisTemplate, jsonMapper);
    }
}
