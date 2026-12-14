package com.ting.system.user.dto;

public final class UserPasswordRule {

    public static final String REGEX = "^(?=.*[A-Za-z])(?=.*\\d).{8,64}$";
    public static final String MESSAGE = "密码 8-64 位，至少包含字母和数字";

    private UserPasswordRule() {
    }
}
