package com.ting.system.monitor.service;

import com.baomidou.mybatisplus.core.mapper.BaseMapper;
import com.baomidou.mybatisplus.core.toolkit.Wrappers;
import com.baomidou.mybatisplus.core.toolkit.support.SFunction;
import com.ting.system.monitor.entity.SysLoginLog;
import com.ting.system.monitor.entity.SysOperLog;
import com.ting.system.monitor.mapper.SysLoginLogMapper;
import com.ting.system.monitor.mapper.SysOperLogMapper;
import lombok.RequiredArgsConstructor;
import lombok.extern.slf4j.Slf4j;
import org.springframework.beans.factory.annotation.Value;
import org.springframework.scheduling.annotation.Scheduled;
import org.springframework.stereotype.Component;

import java.time.Duration;
import java.time.LocalDateTime;

/**
 * 每天凌晨删除过期的登录日志和操作日志。分批删，避免一条大 DELETE 长时间锁表、撑大 binlog。
 * 多实例部署时每个实例都会跑，删除是幂等的，不需要分布式锁。
 */
@Slf4j
@Component
@RequiredArgsConstructor
public class LogRetentionJob {

    private static final int BATCH = 5000;

    private final SysLoginLogMapper loginLogMapper;
    private final SysOperLogMapper operLogMapper;

    @Value("${app.log.retention:180d}")
    private Duration retention;

    @Scheduled(cron = "${app.log.retention-cron:0 30 3 * * *}")
    public void purge() {
        LocalDateTime before = LocalDateTime.now().minus(retention);
        int login = purge(loginLogMapper, SysLoginLog::getCreatedAt, before);
        int oper = purge(operLogMapper, SysOperLog::getCreatedAt, before);
        if (login + oper > 0) {
            log.info("清理过期日志 before={} 登录日志={} 操作日志={}", before, login, oper);
        }
    }

    private static <T> int purge(BaseMapper<T> mapper, SFunction<T, ?> createdAt, LocalDateTime before) {
        int total = 0;
        int deleted;
        do {
            deleted = mapper.delete(Wrappers.<T>lambdaQuery().lt(createdAt, before).last("LIMIT " + BATCH));
            total += deleted;
        } while (deleted == BATCH);
        return total;
    }
}
