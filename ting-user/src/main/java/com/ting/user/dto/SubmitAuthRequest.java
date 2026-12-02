package com.ting.user.dto;

import jakarta.validation.constraints.NotBlank;
import jakarta.validation.constraints.Pattern;
import jakarta.validation.constraints.Size;
import lombok.Data;

@Data
public class SubmitAuthRequest {

    @NotBlank
    @Size(min = 2, max = 16)
    @Pattern(regexp = "^[\u4e00-\u9fa5]{2,16}$", message = "姓名须为2～16个汉字")
    private String realName;

    private String sex;
    /** yyyy-MM-dd，可空 */
    private String birthday;

    @NotBlank
    @Size(min = 15, max = 18)
    private String idCardNo;

    private String idCardAddress;
    private String idCardExpire;

    @NotBlank
    @Pattern(regexp = "^1\\d{10}$", message = "手机号格式不正确")
    private String tel;

    private String email;
    private String address;
    private String emergencyName;
    private String emergencyTel;

    @NotBlank
    private String idCardFront;
    @NotBlank
    private String idCardBack;
    @NotBlank
    private String idCardHolding;
    @NotBlank
    private String licenseFront;
    @NotBlank
    private String licenseBack;
    @NotBlank
    private String licenseHolding;
}
