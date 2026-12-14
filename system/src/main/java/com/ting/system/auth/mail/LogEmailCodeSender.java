package com.ting.system.auth.mail;

import lombok.extern.slf4j.Slf4j;

import java.time.Duration;

/**
 * 开发环境：不发邮件，验证码打到日志里。
 */
@Slf4j
public class LogEmailCodeSender implements EmailCodeSender {

    @Override
    public void send(String email, String code, Duration ttl) {
        log.info("【开发环境邮件】to={} 验证码={} {} 分钟内有效", email, code, ttl.toMinutes());
    }
}
