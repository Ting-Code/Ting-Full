package com.ting.user.entity;

import com.baomidou.mybatisplus.annotation.IdType;
import com.baomidou.mybatisplus.annotation.TableId;
import com.baomidou.mybatisplus.annotation.TableName;
import lombok.Data;

import java.time.LocalDate;
import java.time.LocalDateTime;

@Data
@TableName("user_auth")
public class UserAuth {

    @TableId(type = IdType.AUTO)
    private Long id;
    private Long userId;
    private String realName;
    private String sex;
    private LocalDate birthday;
    private String idCardNo;
    private String idCardAddress;
    private String idCardExpire;
    private String tel;
    private String email;
    private String address;
    private String emergencyName;
    private String emergencyTel;
    private String idCardFront;
    private String idCardBack;
    private String idCardHolding;
    private String licenseFront;
    private String licenseBack;
    private String licenseHolding;
    /** 1已提交待审 2通过 3驳回 */
    private Integer status;
    /** 1已建档人脸 */
    private Integer faceEnrolled;
    private LocalDateTime faceEnrolledAt;
    private LocalDateTime createdAt;
    private LocalDateTime updatedAt;
}
