package com.ting.system.auth.mail;

import lombok.RequiredArgsConstructor;
import org.springframework.mail.SimpleMailMessage;
import org.springframework.mail.javamail.JavaMailSender;

import java.time.Duration;

@RequiredArgsConstructor
public class SmtpEmailCodeSender implements EmailCodeSender {

    private final JavaMailSender mailSender;
    private final String from;

    @Override
    public void send(String email, String code, Duration ttl) {
        SimpleMailMessage message = new SimpleMailMessage();
        message.setFrom(from);
        message.setTo(email);
        message.setSubject("登录验证码");
        message.setText("你的登录验证码是 " + code + "，" + ttl.toMinutes() + " 分钟内有效。如非本人操作请忽略。");
        mailSender.send(message);
    }
}
