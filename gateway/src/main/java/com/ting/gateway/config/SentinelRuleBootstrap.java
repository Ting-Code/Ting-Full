package com.ting.gateway.config;

import com.alibaba.cloud.nacos.NacosConfigManager;
import com.alibaba.nacos.api.config.ConfigService;
import com.alibaba.nacos.api.config.ConfigType;
import com.alibaba.nacos.api.exception.NacosException;
import lombok.RequiredArgsConstructor;
import lombok.extern.slf4j.Slf4j;
import org.springframework.boot.ApplicationArguments;
import org.springframework.boot.ApplicationRunner;
import org.springframework.core.io.ClassPathResource;
import org.springframework.stereotype.Component;

import java.io.IOException;
import java.nio.charset.StandardCharsets;
import java.util.List;

/**
 * Nacos 里还没有限流规则时，把 classpath:sentinel/ 下的默认规则发布上去。
 * 已存在就不动：之后以 Nacos 为准，在控制台改的规则不会被重启覆盖。
 */
@Slf4j
@Component
@RequiredArgsConstructor
public class SentinelRuleBootstrap implements ApplicationRunner {

    public static final String GROUP = "SENTINEL_GROUP";
    private static final List<String> DATA_IDS = List.of("gateway-api-groups.json", "gateway-flow-rules.json");
    private static final long TIMEOUT_MS = 3000;

    private final NacosConfigManager nacosConfigManager;

    @Override
    public void run(ApplicationArguments args) {
        ConfigService configService = nacosConfigManager.getConfigService();
        for (String dataId : DATA_IDS) {
            try {
                if (configService.getConfig(dataId, GROUP, TIMEOUT_MS) != null) {
                    continue;
                }
                String content = new ClassPathResource("sentinel/" + dataId).getContentAsString(StandardCharsets.UTF_8);
                boolean published = configService.publishConfig(dataId, GROUP, content, ConfigType.JSON.getType());
                log.info("发布默认限流规则 {}/{} -> {}", GROUP, dataId, published);
            } catch (NacosException | IOException e) {
                log.warn("发布默认限流规则失败 {}/{}，网关暂不限流", GROUP, dataId, e);
            }
        }
    }
}
