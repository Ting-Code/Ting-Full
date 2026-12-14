package com.ting.system.auth.mail;

import java.time.Duration;

public interface EmailCodeSender {

    void send(String email, String code, Duration ttl);
}
