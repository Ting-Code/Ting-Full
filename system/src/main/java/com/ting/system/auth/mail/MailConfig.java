package com.ting.system.auth.mail;

import com.ting.system.auth.AuthProperties;
import org.springframework.beans.factory.ObjectProvider;
import org.springframework.context.annotation.Bean;
import org.springframework.context.annotation.Configuration;
import org.springframework.mail.javamail.JavaMailSender;

@Configuration(proxyBeanMethods = false)
public class MailConfig {

    /**
     * 配置了 spring.mail.host 才会有 JavaMailSender，此时真发邮件；否则打日志。
     */
    @Bean
    EmailCodeSender emailCodeSender(ObjectProvider<JavaMailSender> mailSender, AuthProperties properties) {
        JavaMailSender sender = mailSender.getIfAvailable();
        return sender == null ? new LogEmailCodeSender() : new SmtpEmailCodeSender(sender, properties.getMailFrom());
    }
}
